package main

import (
	"fmt"
	"regexp"
	"runtime/debug"
	"strings"

	_ "github.com/matteo-psnt/termwise/internal/provider/builtin"
)

// Injected at build time by goreleaser's ldflags. The defaults are what a
// `go install` or a local `go build` reports, which is all either can honestly
// say about where the binary came from.
var (
	version = "dev"
	commit  = "none"
)

// versionString renders what `tw --version` prints. The commit is what makes a
// bug report from a dev build actionable, so it is included whenever there is
// one to show.
func versionString() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		info = nil
	}
	v, c := buildVersion(version, commit, info)
	if c == "none" {
		return v
	}
	return fmt.Sprintf("%s (%s)", v, c)
}

// pseudoVersion matches a Go pseudo-version such as
// v0.1.2-0.20261022043432-ebe03eab4f9c, with any +build suffix.
var pseudoVersion = regexp.MustCompile(`[-.](0\.)?\d{14}-[0-9a-f]{12}(\+[0-9A-Za-z.-]+)?$`)

// buildVersion fills in what ldflags left at its default from the Go build
// info: `go install …@latest` stamps the module version, and a build from a
// checkout stamps the VCS revision. Values set by goreleaser always win.
func buildVersion(version, commit string, info *debug.BuildInfo) (string, string) {
	if info == nil {
		return version, commit
	}
	if version == "dev" && info.Main.Version != "" && info.Main.Version != "(devel)" {
		version = info.Main.Version
		// A source build is stamped with a pseudo-version, which already
		// ends in the revision, or a tag with +dirty: a "(rev)" suffix
		// would only repeat what the version says.
		if pseudoVersion.MatchString(version) || strings.HasSuffix(version, "+dirty") {
			return version, commit
		}
	}
	if commit == "none" {
		var rev string
		var modified bool
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				rev = s.Value
			case "vcs.modified":
				modified = s.Value == "true"
			}
		}
		if rev != "" {
			if len(rev) > 12 {
				rev = rev[:12]
			}
			if modified {
				rev += "-dirty"
			}
			commit = rev
		}
	}
	return version, commit
}
