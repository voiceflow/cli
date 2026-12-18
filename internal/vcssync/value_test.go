package vcssync

import (
	"math"
	"strings"
	"testing"
)

func TestJSNumberFormatsAsJavaScriptDoes(t *testing.T) {
	for value, want := range map[float64]string{
		0:                      "0",
		math.Copysign(0, -1):   "0",
		1:                      "1",
		-5:                     "-5",
		1.5:                    "1.5",
		0.30000000000000004:    "0.30000000000000004",
		0.000001:               "0.000001",
		0.0000001:              "1e-7",
		1e21:                   "1e+21",
		123456789012345678e5:   "1.2345678901234568e+22",
		1.2345678901234569e+23: "1.2345678901234569e+23",
		1765700000000:          "1765700000000",
		math.Inf(1):            "Infinity",
		math.NaN():             "NaN",
		-0.5:                   "-0.5",
		9007199254740993:       "9007199254740992",
		100:                    "100",
		1e100:                  "1e+100",
		2.5e-10:                "2.5e-10",
	} {
		if got := jsNumber(value); got != want {
			t.Errorf("jsNumber(%v) = %q, want %q", value, got, want)
		}
	}
}

func TestMapOrdersArrayIndexKeysFirst(t *testing.T) {
	m := NewMap().Set("b", 1.0).Set("10", 2.0).Set("a", 3.0).Set("2", 4.0).Set("01", 5.0).Set("4294967295", 6.0)
	m.Set("b", 7.0)
	if got := strings.Join(m.Keys(), ","); got != "2,10,b,a,01,4294967295" {
		t.Fatalf("keys = %s", got)
	}
	if value, _ := m.Get("b"); value != 7.0 {
		t.Fatalf("b = %v, want the replaced value in its first position", value)
	}
}

func TestParseJSONKeepsKeyOrderAndStringifyMatchesJSON(t *testing.T) {
	source := `{"z":1,"a":[true,null,{"y":" <&>\u0001"}],"1":{},"e":[],"n":1.50,"big":1e400}`
	value, err := ParseJSON([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"1":{},"z":1,"a":[true,null,{"y":"` + " " + `<&>\u0001"}],"e":[],"n":1.5,"big":null}`
	if got := StringifyJSON(value, ""); got != want {
		t.Fatalf("compact = %s\nwant      %s", got, want)
	}
	indented := StringifyJSON(NewMap().Set("a", []any{1.0, NewMap()}).Set("b", []any{}), "  ")
	if indented != "{\n  \"a\": [\n    1,\n    {}\n  ],\n  \"b\": []\n}" {
		t.Fatalf("indented = %s", indented)
	}
}

func TestJSStringAndTruthyFollowJavaScript(t *testing.T) {
	for _, tc := range []struct {
		value any
		str   string
		truth bool
	}{
		{nil, "null", false},
		{true, "true", true},
		{0.0, "0", false},
		{math.NaN(), "NaN", false},
		{"", "", false},
		{"no", "no", true},
		{[]any{1.0, nil, "a"}, "1,,a", true},
		{NewMap(), "[object Object]", true},
	} {
		if got := jsString(tc.value); got != tc.str {
			t.Errorf("jsString(%v) = %q, want %q", tc.value, got, tc.str)
		}
		if got := truthy(tc.value); got != tc.truth {
			t.Errorf("truthy(%v) = %v, want %v", tc.value, got, tc.truth)
		}
	}
}

func TestDecodeUTF8ReplacesEachInvalidByte(t *testing.T) {
	if got := decodeUTF8([]byte("a\xff\xfeb")); got != "a��b" {
		t.Fatalf("decodeUTF8 = %q", got)
	}
}
