// Package ruleset identifies the build and its embedded rules under QR4 and QR19–QR20.
// It performs no runtime file access or process launch.
package ruleset

import (
	"fmt"
	"io/fs"
	"regexp"
	"runtime/debug"
	"strings"

	"github.com/vinnyp/press-quality-lab/docs/specs"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

const (
	JudgeVersion       = "1.1"
	ConformanceVersion = "2.0"
	SteeringVersion    = "1.3"
)

// Specification identifies one specification's text and schemas.
type Specification struct {
	Version string `json:"version"`
	Digest  string `json:"digest"`
}

// Result is the single answer for a build. Nil Name and Reason mean no value.
type Result struct {
	Name        *string       `json:"name"`
	Reason      *string       `json:"reason"`
	Commit      string        `json:"commit"`
	Judge       Specification `json:"judge"`
	Conformance Specification `json:"conformance"`
	Steering    Specification `json:"steering"`
}

type entry struct {
	name  string
	rules [3]Specification
}

// BinaryCommit applies QR4 to supplied build information without querying it.
func BinaryCommit(info debug.BuildInfo) string {
	revision, modified := "", ""
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			revision = s.Value
		case "vcs.modified":
			modified = s.Value
		}
	}
	if len(revision) == 40 && strings.Trim(revision, "0123456789abcdef") == "" && modified == "false" {
		return revision
	}
	return "unknown"
}

// Describe returns the identity of this build's embedded rules. An invalid list
// is an engine fault; callers must handle its error before reading a subject.
func Describe(info debug.BuildInfo) (Result, error) {
	files := specs.Files()
	data, err := fs.ReadFile(files, "approved.json")
	if err != nil {
		return Result{}, err
	}
	return describe(files, data, info)
}

func describe(files fs.FS, data []byte, info debug.BuildInfo) (Result, error) {
	entries, err := readList(data)
	if err != nil {
		return Result{}, err
	}
	rules := [3]Specification{{Version: JudgeVersion}, {Version: ConformanceVersion}, {Version: SteeringVersion}}
	for i, folder := range []string{"judge", "conformance", "steering"} {
		rules[i].Digest, err = folderDigest(files, folder)
		if err != nil {
			return Result{}, err
		}
	}
	result := Result{Commit: BinaryCommit(info), Judge: rules[0], Conformance: rules[1], Steering: rules[2]}
	reason := "unknown_commit"
	if result.Commit != "unknown" {
		reason = "no_match"
		for _, e := range entries {
			if e.rules[0].Digest == rules[0].Digest && e.rules[1].Digest == rules[1].Digest && e.rules[2].Digest == rules[2].Digest {
				name := e.name
				result.Name = &name
			}
		}
	}
	if result.Name == nil {
		result.Reason = &reason
	}
	return result, nil
}

func folderDigest(files fs.FS, folder string) (string, error) {
	var entries []plan.Entry
	for _, pattern := range []string{folder + "/*.md", folder + "/schema/*.json"} {
		paths, err := fs.Glob(files, pattern)
		if err != nil {
			return "", err
		}
		for _, path := range paths {
			if path == folder+"/CHANGES.md" || path == folder+"/CASES.md" {
				continue
			}
			data, err := fs.ReadFile(files, path)
			if err != nil {
				return "", err
			}
			entries = append(entries, plan.Entry{Path: strings.TrimPrefix(path, folder+"/"), Data: data})
		}
	}
	return plan.SeedDigest(entries)
}

func readList(data []byte) ([]entry, error) {
	// Compile on use so importing ruleset adds no launcher initialization task.
	namePattern := regexp.MustCompile(`^rules-[1-9][0-9]*$`)
	versionPattern := regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	digestPattern := regexp.MustCompile(`^[0-9a-f]{64}$`)
	value, ok := strictjson.Read(data, strictjson.Bounds{Bytes: len(data), Depth: 4, NumberChars: len(data), ExponentDigits: len(data)}, nil)
	root, object := value.(strictjson.Object)
	if !ok || !object || len(root) != 1 {
		return nil, fmt.Errorf("invalid approved list: expected only approved")
	}
	rows, ok := root["approved"].(strictjson.Array)
	if !ok || len(rows) > 1024 {
		return nil, fmt.Errorf("invalid approved list: expected at most 1024 entries")
	}
	entries := make([]entry, 0, len(rows))
	names := map[string]bool{}
	for _, row := range rows {
		o, ok := row.(strictjson.Object)
		name, nameOK := o["name"].(string)
		if !ok || !nameOK || len(o) != 4 || !namePattern.MatchString(name) {
			return nil, fmt.Errorf("invalid approved list: entry shape or name")
		}
		if names[name] {
			return nil, fmt.Errorf("invalid approved list: repeated name %s", name)
		}
		names[name] = true
		e := entry{name: name}
		for i, key := range []string{"judge", "conformance", "steering"} {
			s, ok := o[key].(strictjson.Object)
			version, versionOK := s["version"].(string)
			digest, digestOK := s["digest"].(string)
			if !ok || !versionOK || !digestOK || len(s) != 2 || !versionPattern.MatchString(version) || !digestPattern.MatchString(digest) {
				return nil, fmt.Errorf("invalid approved list: %s version or digest", key)
			}
			e.rules[i] = Specification{Version: version, Digest: digest}
		}
		entries = append(entries, e)
	}
	return entries, nil
}
