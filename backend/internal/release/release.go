// Package release tells a production build from a dev one. `main` is
// production: an image built from main is a release, numbered by the VERSION
// file (kept by release-please); any other branch is dev, shown with its name
// and commit. The Dockerfile bakes the values in with -ldflags.
package release

import (
	"regexp"
	"strings"
)

const productionRef = "main"

var versionRe = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

type Info struct {
	Release string `json:"release"`
	Version string `json:"version"`
	Ref     string `json:"ref"`
	SHA     string `json:"sha"`
	BuiltAt string `json:"builtAt"`
	Channel string `json:"channel"`
}

func New(version, ref, sha, builtAt string) Info {
	i := Info{Ref: strings.TrimSpace(ref), BuiltAt: strings.TrimSpace(builtAt), Channel: "dev"}
	if v := strings.TrimSpace(version); versionRe.MatchString(v) {
		i.Version = v
	}
	i.SHA = strings.TrimSpace(sha)
	if len(i.SHA) > 12 {
		i.SHA = i.SHA[:12]
	}
	if i.Ref == productionRef && i.Version != "" {
		i.Release, i.Channel = "v"+i.Version, "release"
	}
	return i
}

func (i Info) Label() string {
	if i.Release != "" {
		return i.Release
	}
	switch {
	case i.Ref != "" && i.SHA != "":
		return "dev · " + i.Ref + "@" + i.SHA
	case i.Ref != "" || i.SHA != "":
		return "dev · " + i.Ref + i.SHA
	}
	return "dev"
}
