package gatewaywire

import (
	"runtime/debug"
	"slices"
	"strings"
	"testing"
)

func buildFixture() debug.BuildInfo {
	return debug.BuildInfo{Main: debug.Module{Path: "example.invalid/synthetic", Version: "v1.0.0"}, Settings: []debug.BuildSetting{
		{Key: "vcs.revision", Value: strings.Repeat("a", 40)},
		{Key: "vcs.modified", Value: "false"},
		{Key: "-tags", Value: ""},
		{Key: "CGO_ENABLED", Value: "0"},
		{Key: "GOOS", Value: "darwin"},
		{Key: "GOARCH", Value: "arm64"},
	}}
}
func TestBuildIdentity(t *testing.T) {
	control := buildFixture()
	baseline, err := BuildIdentity(&control)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"module", "version", "vcs.revision", "vcs.modified", "-tags", "CGO_ENABLED", "GOOS", "GOARCH", "missing_tags", "settings_order", "unrelated_setting"} {
		t.Run(name, func(t *testing.T) {
			other := buildFixture()
			same := false
			switch name {
			case "module":
				other.Main.Path = "example.invalid/other"
			case "version":
				other.Main.Version = "v1.0.1"
			case "missing_tags":
				other.Settings = slices.DeleteFunc(other.Settings, func(s debug.BuildSetting) bool { return s.Key == "-tags" })
			case "settings_order":
				slices.Reverse(other.Settings)
				same = true
			case "unrelated_setting":
				other.Settings = append(other.Settings, debug.BuildSetting{Key: "unrelated", Value: "different"})
				same = true
			default:
				for i := range other.Settings {
					if other.Settings[i].Key == name {
						other.Settings[i].Value = map[string]string{"vcs.revision": strings.Repeat("b", 40), "vcs.modified": "true", "-tags": "scripted", "CGO_ENABLED": "1", "GOOS": "linux", "GOARCH": "amd64"}[name]
					}
				}
			}
			got, err := BuildIdentity(&other)
			if err != nil {
				t.Fatal(err)
			}
			if (got == baseline) != same {
				t.Fatalf("%s: same identity = %v, want %v", name, got == baseline, same)
			}
		})
	}
}
