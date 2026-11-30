package main

import (
	"fmt"
	"runtime/debug"
	"slices"
	"strings"
)

type binaryProvenance struct {
	Role       string   `json:"role"`
	GoVersion  string   `json:"go_version"`
	CGO        string   `json:"cgo_enabled"`
	Arch       string   `json:"goarch"`
	OS         string   `json:"goos"`
	ARM64      *string  `json:"goarm64"`
	Tags       []string `json:"tags"`
	Experiment *string  `json:"goexperiment"`
	Revision   *string  `json:"vcs_revision"`
	Modified   *bool    `json:"vcs_modified"`
	FIPS       *string  `json:"gofips140"`
	GCFlags    *string  `json:"gcflags"`
	LDFlags    *string  `json:"ldflags"`
}

func provenance(info *debug.BuildInfo, role string) (binaryProvenance, error) {
	p := binaryProvenance{Role: role, GoVersion: info.GoVersion, Tags: []string{}}
	settings := map[string]string{}
	for _, s := range info.Settings {
		if _, exists := settings[s.Key]; exists {
			return p, fmt.Errorf("duplicate build setting")
		}
		settings[s.Key] = s.Value
	}
	p.CGO, p.Arch, p.OS = settings["CGO_ENABLED"], settings["GOARCH"], settings["GOOS"]
	for key, target := range map[string]**string{"GOARM64": &p.ARM64, "GOEXPERIMENT": &p.Experiment, "vcs.revision": &p.Revision, "GOFIPS140": &p.FIPS, "-gcflags": &p.GCFlags, "-ldflags": &p.LDFlags} {
		if value, ok := settings[key]; ok {
			v := value
			*target = &v
		}
	}
	if tags, ok := settings["-tags"]; ok && tags != "" {
		p.Tags = strings.Split(tags, ",")
	}
	if modified, ok := settings["vcs.modified"]; ok {
		if modified != "true" && modified != "false" {
			return p, fmt.Errorf("invalid modified setting")
		}
		value := modified == "true"
		p.Modified = &value
	}
	return p, nil
}

func checkProvenance(binaries []binaryProvenance, m manifest, pin, arch, commit string) bool {
	seen := map[string]bool{}
	valid := true
	for _, b := range binaries {
		roleFound, tagsFound := false, false
		for _, r := range m.Roles {
			if r.Name != b.Role {
				continue
			}
			roleFound = true
			for _, tags := range r.TagSets {
				tagsFound = tagsFound || sameTags(tags, b.Tags)
			}
		}
		if !roleFound || !tagsFound || b.GoVersion != "go"+pin || b.CGO != "0" || b.OS != "darwin" || b.Arch != arch || b.ARM64 == nil || *b.ARM64 != "v8.0" || b.FIPS != nil || b.Experiment != nil || b.GCFlags != nil || b.LDFlags != nil || b.Revision == nil || *b.Revision != commit || b.Modified == nil || *b.Modified {
			valid = false
		}
		seen[b.Role] = true
	}
	for _, r := range m.Roles {
		if !seen[r.Name] {
			valid = false
		}
	}
	return valid
}

func canonicalTags(tags []string) []string {
	result := append([]string{}, tags...)
	slices.Sort(result)
	return slices.Compact(result)
}
func sameTags(a, b []string) bool { return slices.Equal(canonicalTags(a), canonicalTags(b)) }
