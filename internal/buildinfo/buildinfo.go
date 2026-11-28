// Package buildinfo holds the version of the running build. Version and
// Commit are set at build time with -ldflags -X (see the Dockerfile and the
// Makefile); a plain `go build` in a git checkout still finds the commit.
package buildinfo

import "runtime/debug"

// DefaultRepoURL is the upstream repository.
const DefaultRepoURL = "https://github.com/igorrius/homelander-bot"

var (
	// Version is the release tag (for example v0.3.1); empty for builds that
	// are not releases.
	Version string
	// Commit is the full commit SHA the build was made from; may be empty.
	Commit string
	// RepoURL is the repository the build comes from; a fork may override it.
	RepoURL = DefaultRepoURL
)

// readRevision returns the VCS revision Go stamped into the binary, if any.
var readRevision = func() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" {
			return s.Value
		}
	}
	return ""
}

// FullCommit is the commit SHA of the build, or "" if it is unknown.
func FullCommit() string {
	if Commit != "" {
		return Commit
	}
	return readRevision()
}

// Display is what people see: the tag, else the short commit, else "dev".
func Display() string {
	if Version != "" {
		return Version
	}
	if c := FullCommit(); c != "" {
		return c[:min(7, len(c))]
	}
	return "dev"
}

// Link is where Display points on GitHub: the tag's tree, else the commit,
// else "" for a dev build.
func Link() string {
	if Version != "" {
		return RepoURL + "/tree/" + Version
	}
	if c := FullCommit(); c != "" {
		return RepoURL + "/commit/" + c
	}
	return ""
}
