package service

import "testing"

func TestSubjectWithOrg(t *testing.T) {
	cases := map[[2]string]string{
		{"חוזה לחתימה", "מתנ\"ס רמות"}: "חוזה לחתימה – מתנ\"ס רמות",
		{"חוזה לחתימה", ""}:            "חוזה לחתימה",
		{"חוזה לחתימה", "  "}:          "חוזה לחתימה",
	}
	for in, want := range cases {
		if got := subjectWithOrg(in[0], in[1]); got != want {
			t.Errorf("subjectWithOrg(%q, %q) = %q, want %q", in[0], in[1], got, want)
		}
	}
}
