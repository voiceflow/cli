package update

import "testing"

func TestNewerThan(t *testing.T) {
	for _, tc := range []struct {
		candidate, current string
		want               bool
	}{
		{"0.368.0", "0.367.0", true},
		{"v0.368.0", "0.367.9", true},
		{"0.368.0", "0.368.0", false},
		{"0.367.0", "0.368.0", false},
		{"1.0.0", "0.999.999", true},
		{"0.10.0", "0.9.0", true},
		{"0.368.0", "0.368.0-rc.1", true},
		{"0.368.0-rc.2", "0.368.0-rc.1", true},
		{"0.368.0-rc.10", "0.368.0-rc.9", true},
		{"0.368.0-rc.1", "0.368.0-1", true},
		{"0.368.0-rc.1.1", "0.368.0-rc.1", true},
		{"0.368.0+build", "0.368.0", false},
		{"not-a-version", "0.1.0", false},
		{"0.2.0", "(devel)", false},
	} {
		if got := newerThan(tc.candidate, tc.current); got != tc.want {
			t.Errorf("newerThan(%q, %q) = %v, want %v", tc.candidate, tc.current, got, tc.want)
		}
	}
}

func TestIsRelease(t *testing.T) {
	for version, want := range map[string]bool{
		"v0.368.0":                               true,
		"0.368.0":                                true,
		"v0.368.0-rc.1":                          false,
		"v0.368.1-0.20261216120000-1f1abf0aaa69": false,
		"v0.368.0+dirty":                         false,
		"(devel)":                                false,
		"":                                       false,
		"v0.368":                                 false,
		"v01.2.3":                                false,
	} {
		if got := isRelease(version); got != want {
			t.Errorf("isRelease(%q) = %v, want %v", version, got, want)
		}
	}
}
