package release

import "testing"

func TestMainWithAValidVersionIsARelease(t *testing.T) {
	i := New(" 0.2.0\n", "main", "0123456789abcdef0123", "2026-11-29T10:00:00Z")
	if i.Release != "v0.2.0" || i.Version != "0.2.0" || i.Channel != "release" || i.SHA != "0123456789ab" {
		t.Fatalf("got %+v", i)
	}
	if i.Label() != "v0.2.0" {
		t.Fatalf("label %q", i.Label())
	}
}

func TestAnyOtherBuildIsDev(t *testing.T) {
	cases := []struct{ version, ref, sha, label string }{
		{"0.2.0", "release-0.x", "abcdef1234567", "dev · release-0.x@abcdef123456"},
		{"0.2.0", "demo/maaleramot", "", "dev · demo/maaleramot"},
		{"garbage", "main", "abc", "dev · main@abc"},
		{"", "", "", "dev"},
	}
	for _, c := range cases {
		i := New(c.version, c.ref, c.sha, "")
		if i.Release != "" || i.Channel != "dev" || i.Label() != c.label {
			t.Errorf("New(%q, %q, %q) = %+v, label %q", c.version, c.ref, c.sha, i, i.Label())
		}
	}
}

func TestVersionIsKeptOnDevBuilds(t *testing.T) {
	if i := New("0.2.0", "release-0.x", "abc", ""); i.Version != "0.2.0" {
		t.Fatalf("version %q", i.Version)
	}
}
