# syntax=docker/dockerfile:1

# The web and go stages run on the build machine and Go cross-compiles for the
# target platform, so an arm64 image builds on amd64 without emulation. Only the
# final stage is per-platform, and it must not RUN anything.
FROM --platform=$BUILDPLATFORM node:26-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS go
# BuildKit sets these per target platform. No defaults here: a default would
# override BuildKit's value. Left empty, Go builds for the machine it runs on.
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/homelander ./cmd/homelander \
 && mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=go /out/homelander /homelander
# The database directory must belong to the unprivileged user; a fresh volume
# mounted here takes these permissions.
COPY --from=go --chown=nonroot:nonroot /out/data /data
ENV DATABASE_PATH=/data/homelander.db
EXPOSE 8080
USER nonroot
ENTRYPOINT ["/homelander"]
