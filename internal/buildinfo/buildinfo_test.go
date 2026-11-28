package buildinfo

import "testing"

func TestDisplay(t *testing.T) {
	tests := []struct {
		name, version, commit, vcs, want, wantCommit string
	}{
		{"tag wins", "v0.3.1", "0123456789abcdef", "", "v0.3.1", "0123456789abcdef"},
		{"commit from ldflags", "", "0123456789abcdef", "fedcba9876543", "0123456", "0123456789abcdef"},
		{"commit from vcs", "", "", "fedcba9876543", "fedcba9", "fedcba9876543"},
		{"short commit kept whole", "", "abc", "", "abc", "abc"},
		{"nothing", "", "", "", "dev", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func(v, c string, r func() string) { Version, Commit, readRevision = v, c, r }(Version, Commit, readRevision)
			Version, Commit = tt.version, tt.commit
			readRevision = func() string { return tt.vcs }
			if got := Display(); got != tt.want {
				t.Errorf("Display() = %q, want %q", got, tt.want)
			}
			if got := FullCommit(); got != tt.wantCommit {
				t.Errorf("FullCommit() = %q, want %q", got, tt.wantCommit)
			}
		})
	}
}
