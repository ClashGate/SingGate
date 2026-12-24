package version

import (
	"strconv"
	"strings"
)

// Compared as integer segments (0.01 < 0.02 < ... < 0.09 < 0.10): never write 0.1 or 0.2.
const (
	Version           = "0.38"
	BuildTag          = "20261224-v0.38"
	RepoOwner         = "ClashGate"
	RepoName          = "SingGate"
	RepoSlug          = RepoOwner + "/" + RepoName
	RepoURL           = "https://github.com/" + RepoSlug
	SingBoxMinVersion = "1.14.0"
)

// Panel versions are numeric on both channels. Package the channel into the
// binary so a rollback restores the matching update feed as well.
var Running = Version
var ReleaseChannel = "stable"

// ParseTuple parses a dotted version string (with optional leading "v" and suffix like "-rc1")
// into integer segments for numeric comparison.
func ParseTuple(v string) []int {
	s := strings.TrimSpace(v)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	if idx := strings.IndexAny(s, "-+ "); idx >= 0 {
		s = s[:idx]
	}
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil
		}
		out = append(out, n)
	}
	return out
}

// Compare compares two dotted version strings segment-by-segment.
// Returns -1 if a < b, 0 if a == b, 1 if a > b.
func Compare(a, b string) int {
	ta := ParseTuple(a)
	tb := ParseTuple(b)
	n := len(ta)
	if len(tb) > n {
		n = len(tb)
	}
	for i := 0; i < n; i++ {
		va, vb := 0, 0
		if i < len(ta) {
			va = ta[i]
		}
		if i < len(tb) {
			vb = tb[i]
		}
		if va < vb {
			return -1
		}
		if va > vb {
			return 1
		}
	}
	return 0
}
