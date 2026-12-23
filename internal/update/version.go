package update

import (
	"strconv"
	"strings"
)

// semver is a parsed MAJOR.MINOR.PATCH[-PRERELEASE][+BUILD] version.
type semver struct {
	core       [3]int
	prerelease []string
	build      string
}

// parseSemver parses a semantic version, with or without a leading "v". It
// returns false for anything else, including Go's "(devel)".
func parseSemver(version string) (semver, bool) {
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	var parsed semver
	version, parsed.build, _ = strings.Cut(version, "+")
	version, prerelease, hasPrerelease := strings.Cut(version, "-")
	if hasPrerelease {
		if prerelease == "" {
			return semver{}, false
		}
		parsed.prerelease = strings.Split(prerelease, ".")
	}
	parts := strings.Split(version, ".")
	if len(parts) != 3 {
		return semver{}, false
	}
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 || part == "" || (len(part) > 1 && part[0] == '0') {
			return semver{}, false
		}
		parsed.core[i] = n
	}
	return parsed, true
}

// IsRelease reports whether version is a plain release such as v0.368.0.
// Prereleases, Go pseudo-versions and "+dirty" builds are not releases.
func IsRelease(version string) bool {
	parsed, ok := parseSemver(version)
	return ok && parsed.prerelease == nil && parsed.build == ""
}

// newerThan reports whether candidate is a newer version than current. It is
// false when either does not parse, so a malformed version never prompts an
// update.
func newerThan(candidate, current string) bool {
	a, okA := parseSemver(candidate)
	b, okB := parseSemver(current)
	return okA && okB && compareSemver(a, b) > 0
}

// compareSemver orders two versions by semver precedence; build metadata is
// ignored.
func compareSemver(a, b semver) int {
	for i := range a.core {
		if a.core[i] != b.core[i] {
			return compareInts(a.core[i], b.core[i])
		}
	}
	// A release outranks any prerelease of the same version.
	switch {
	case a.prerelease == nil && b.prerelease == nil:
		return 0
	case a.prerelease == nil:
		return 1
	case b.prerelease == nil:
		return -1
	}
	for i := 0; i < len(a.prerelease) && i < len(b.prerelease); i++ {
		if c := comparePrereleaseIdentifier(a.prerelease[i], b.prerelease[i]); c != 0 {
			return c
		}
	}
	return compareInts(len(a.prerelease), len(b.prerelease))
}

// comparePrereleaseIdentifier compares numeric identifiers numerically and
// ranks them below alphanumeric ones, as semver specifies.
func comparePrereleaseIdentifier(a, b string) int {
	na, errA := strconv.Atoi(a)
	nb, errB := strconv.Atoi(b)
	switch {
	case errA == nil && errB == nil:
		return compareInts(na, nb)
	case errA == nil:
		return -1
	case errB == nil:
		return 1
	}
	return strings.Compare(a, b)
}

func compareInts(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
