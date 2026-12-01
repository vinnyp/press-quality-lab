package main

import (
	"runtime/debug"
	"strings"
	"testing"
)

func goodBuildInfo() *debug.BuildInfo {
	return &debug.BuildInfo{GoVersion: "go1.27.4", Settings: []debug.BuildSetting{
		{Key: "CGO_ENABLED", Value: "0"}, {Key: "GOOS", Value: "darwin"}, {Key: "GOARCH", Value: "arm64"}, {Key: "GOARM64", Value: "v8.0"}, {Key: "vcs.revision", Value: strings.Repeat("a", 40)}, {Key: "vcs.modified", Value: "false"},
	}}
}
// QR10: this test checks the clause's behavior.
func TestProvenanceFields(t *testing.T) {
	m := manifest{Roles: []role{{Name: "pql-suite", TagSets: [][]string{{}}}}}
	check := func(info *debug.BuildInfo) bool {
		p, err := provenance(info, "pql-suite")
		if err != nil {
			t.Fatal(err)
		}
		return checkProvenance([]binaryProvenance{p}, m, "1.27.4", "arm64", strings.Repeat("a", 40))
	}
	if !check(goodBuildInfo()) {
		t.Fatal("positive control refused")
	}
	for _, row := range []struct{ name, key, value string }{
		{"CGO", "CGO_ENABLED", "1"}, {"OS", "GOOS", "linux"}, {"Arch", "GOARCH", "amd64"}, {"ARM64", "GOARM64", "v9.0"}, {"FIPS", "GOFIPS140", "off"}, {"Experiment", "GOEXPERIMENT", "synthetic"}, {"GCFlags", "-gcflags", "-N"}, {"LDFlags", "-ldflags", "-s"}, {"Revision", "vcs.revision", strings.Repeat("b", 40)}, {"Modified", "vcs.modified", "true"}, {"Tags", "-tags", "scripted"},
	} {
		t.Run(row.name, func(t *testing.T) {
			info := goodBuildInfo()
			found := false
			for i := range info.Settings {
				if info.Settings[i].Key == row.key {
					info.Settings[i].Value = row.value
					found = true
				}
			}
			if !found {
				info.Settings = append(info.Settings, debug.BuildSetting{Key: row.key, Value: row.value})
			}
			if check(info) {
				t.Fatal("altered field accepted")
			}
		})
	}
	t.Run("GoVersion", func(t *testing.T) {
		info := goodBuildInfo()
		info.GoVersion = "go1.27.3"
		if check(info) {
			t.Fatal("altered version accepted")
		}
	})
	t.Run("MissingRole", func(t *testing.T) {
		m.Roles = append(m.Roles, role{Name: "pql", Packages: []string{"cmd/pql"}, TagSets: [][]string{{}}})
		if check(goodBuildInfo()) {
			t.Fatal("missing role accepted")
		}
	})
}

// QR9, QR10: this test checks the clause's behavior.
func TestHelperRoleAttribution(t *testing.T) {
	info := goodBuildInfo()
	info.Path = "github.com/vinnyp/press-quality-lab/cmd/pql"
	m := manifest{Roles: []role{{Name: runnerRole, TagSets: [][]string{{}}}, {Name: "pql", Packages: []string{"cmd/pql"}, TagSets: [][]string{{}}}}}
	if got, err := roleForBuild(info, m); err != nil || got != "pql" {
		t.Fatalf("role=%s err=%v", got, err)
	}
	info.Path = "github.com/vinnyp/press-quality-lab/cmd/other"
	if _, err := roleForBuild(info, m); err == nil || err.Error() != "unlisted binary role" {
		t.Fatalf("wrong package: %v", err)
	}
	info.Path = "github.com/vinnyp/press-quality-lab/cmd/pql"
	m.Roles = append(m.Roles, role{Name: "other", Packages: []string{"cmd/pql"}, TagSets: [][]string{{}}})
	if _, err := roleForBuild(info, m); err == nil || err.Error() != "ambiguous binary role" {
		t.Fatalf("%v", err)
	}
	m.Roles = m.Roles[:1]
	if _, err := roleForBuild(info, m); err == nil || err.Error() != "unlisted binary role" {
		t.Fatalf("%v", err)
	}
}

// QR9, QR10: this test checks the clause's behavior.
func TestReversedTagOrder(t *testing.T) {
	info := goodBuildInfo()
	info.Settings = append(info.Settings, debug.BuildSetting{Key: "-tags", Value: "macos_evidence,necessity_test"})
	p, err := provenance(info, "test")
	if err != nil {
		t.Fatal(err)
	}
	m := manifest{Roles: []role{{Name: "test", TagSets: [][]string{{"necessity_test", "macos_evidence"}}}}}
	ordered := p
	ordered.Tags = []string{"necessity_test", "macos_evidence"}
	if !checkProvenance([]binaryProvenance{ordered}, m, "1.27.4", "arm64", strings.Repeat("a", 40)) {
		t.Fatal("ordered control refused")
	}
	if checkProvenance([]binaryProvenance{p}, m, "1.27.4", "arm64", strings.Repeat("a", 40)) {
		t.Fatal("reversed tags accepted")
	}
}

// QR9: this test checks the clause's behavior.
func TestMainPackageTestSuffix(t *testing.T) {
	info := goodBuildInfo()
	info.Path = "github.com/vinnyp/press-quality-lab/cmd/probe.test"
	m := manifest{Roles: []role{{Name: "probe", Packages: []string{"cmd/probe.test"}, TagSets: [][]string{{}}}}}
	if got, err := roleForBuild(info, m); err != nil || got != "probe" {
		t.Fatalf("role=%s err=%v", got, err)
	}
}
