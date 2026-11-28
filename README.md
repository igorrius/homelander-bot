# Homelander

A bot and a web system for a residential community: the people of one or several houses who share
common chats. It knows who the residents are (verified phone number and messenger account), lets a
few admins manage houses, apartments and people, and will post automatic information into the
community chats through optional modules.

Status: early development. See the [design](docs/superpowers/specs/2026-11-27-m0-m1-foundation-and-identity-design.md)
and the [project board](https://github.com/users/igorrius/projects/15).

## Run it

Each [release](https://github.com/igorrius/homelander-bot/releases) publishes a signed image for
`amd64` and `arm64` (`ghcr.io/igorrius/homelander-bot`), binaries, and a ready `compose.yaml`.

- Your own server or a Raspberry Pi: [docs/deploy-docker.md](docs/deploy-docker.md).
- Railway: [docs/deploy-railway.md](docs/deploy-railway.md).
- Upgrading: [docs/upgrading.md](docs/upgrading.md). Cutting a release: [docs/releasing.md](docs/releasing.md).

## Quick start (development)

```bash
cp .env.example .env
make build
make run
```

Configuration comes only from environment variables; see [.env.example](.env.example).
Details: [docs/development.md](docs/development.md). Deploying: [docs/deploy-railway.md](docs/deploy-railway.md). Connecting an AI agent (Claude) through MCP: [docs/mcp.md](docs/mcp.md). Backups and restore: [docs/backups.md](docs/backups.md). Decisions: [docs/adr](docs/adr/README.md).

## Licence

[MIT](LICENSE)
