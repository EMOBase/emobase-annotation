package indexname

import "testing"

func TestFromVersionName(t *testing.T) {
	cases := map[string]string{
		"v0.0.1":       "v0.0.1",
		"Release 2.1":  "release_2.1",
		"A  B":         "a_b",
		"x/y*z":        "x_y_z",
		"_-+lead":      "lead",
		"OGS3 (final)": "ogs3_(final)",
	}
	for in, want := range cases {
		if got := FromVersionName(in); got != want {
			t.Errorf("FromVersionName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestName(t *testing.T) {
	if got := Name("lsta-annotation", KindPhenotypes, "v1"); got != "lsta-annotation-phenotypes-v1" {
		t.Errorf("got %q", got)
	}
}
