package main

import (
	"bytes"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/confine"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
)

type hostFacts struct {
	Version string `json:"os_version"`
	Build   string `json:"os_build"`
	Arch    string `json:"arch"`
}
type unknownEntry struct {
	Operation string `json:"operation"`
	Profile   string `json:"profile"`
}
type loggedTest struct {
	ID         string `json:"id"`
	Result     string `json:"result"`
	PassedRuns int    `json:"passed_runs"`
	Runs       int    `json:"runs"`
}
type evidenceLog struct {
	LogVersion   string             `json:"log_version"`
	SpecVersion  string             `json:"spec_version"`
	Host         hostFacts          `json:"host"`
	Commit       string             `json:"tested_commit"`
	Manifest     string             `json:"manifest_sha256"`
	Subject      string             `json:"subject_profile_sha256"`
	Computation  string             `json:"computation_profile_sha256"`
	Requirements string             `json:"requirements_sha256"`
	Unknown      []unknownEntry     `json:"census_unknown"`
	Scale        int                `json:"budget_scale"`
	TreeClean    bool               `json:"tree_clean"`
	Tests        []loggedTest       `json:"tests"`
	Binaries     []binaryProvenance `json:"binaries"`
}
type runDependencies struct {
	Host  func([]string) (hostFacts, error)
	Self  func() (*debug.BuildInfo, bool)
	Info  func(string) (*debug.BuildInfo, error)
	Build func(string, string, string, string, []string) error
	Run   func(string, string, string, string, []string, time.Duration) ([]byte, error)
	Now   func() time.Time
}

func defaultRunDependencies() runDependencies {
	return runDependencies{readHost, debug.ReadBuildInfo, buildinfo.ReadFile, suitebuild.CompileTest, suitebuild.TestJSONTimeout, time.Now}
}
func readHost(caller []string) (hostFacts, error) {
	h := hostFacts{}
	if runtime.GOOS != "darwin" {
		return h, fmt.Errorf("host is not macOS")
	}
	for key, target := range map[string]*string{"kern.osproductversion": &h.Version, "kern.osversion": &h.Build, "hw.machine": &h.Arch} {
		cmd := exec.Command("/usr/sbin/sysctl", "-n", key)
		cmd.Env = processEnvironment(caller)
		data, err := cmd.Output()
		if err != nil {
			return h, fmt.Errorf("host fact unavailable")
		}
		*target = strings.TrimSuffix(string(data), "\n")
	}
	return h, nil
}
func roleForBuild(info *debug.BuildInfo, m manifest) (string, error) {
	p, err := provenance(info, "")
	if err != nil {
		return "", err
	}
	pkg := strings.TrimPrefix(info.Path, "github.com/vinnyp/press-quality-lab/")

	found := ""
	for _, r := range m.Roles {
		if !slices.Contains(r.Packages, pkg) {
			continue
		}
		for _, tags := range r.TagSets {
			if sameTags(tags, p.Tags) {
				if found != "" && found != r.Name {
					return "", fmt.Errorf("ambiguous binary role")
				}
				found = r.Name
			}
		}
	}
	if found == "" {
		return "", fmt.Errorf("unlisted binary role")
	}
	return found, nil
}
func invalidate(o *outcome) {
	for i := range o.Tests {
		o.Tests[i].Result = "not_evaluated"
	}
}
func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func checkEvidenceOutput(out string) error {
	if _, err := os.Lstat(out); err == nil {
		return fmt.Errorf("evidence output directory must be new")
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("evidence output directory's parent must be an existing directory")
	}
	parent, err := os.Stat(filepath.Dir(out))
	if err != nil || !parent.IsDir() {
		return fmt.Errorf("evidence output directory's parent must be an existing directory")
	}
	return nil
}

// runSuite owns its temporary build and provenance directories. Its output
// contains only typed, schema-checked evidence; subprocess output never reaches it.
func runSuite(root, out string, scale int, caller []string, o *outcome, deps runDependencies) (resultErr error) {
	fail := func(err error) error { invalidate(o); return err }
	if err := checkEvidenceOutput(out); err != nil {
		return fail(err)
	}
	listedRunner := false
	for _, role := range o.Manifest.Roles {
		listedRunner = listedRunner || role.Name == runnerRole
	}
	if !listedRunner {
		return fail(fmt.Errorf("unlisted runner role"))
	}
	work, err := os.MkdirTemp("", "pql-suite-*")
	if err != nil {
		return fail(err)
	}
	defer func() {
		if err := os.RemoveAll(work); err != nil && resultErr == nil {
			resultErr = err
		}
	}()
	provDir := filepath.Join(work, "provenance")
	if err := os.Mkdir(provDir, 0700); err != nil {
		return fail(err)
	}
	timeout := time.Duration(0)
	for _, b := range o.Manifest.Budgets {
		if b.Name == "test_run_timeout" && b.Kind == "fixed" {
			seconds, err := strconv.ParseFloat(string(b.Seconds), 64)
			if err != nil || seconds <= 0 {
				return fail(fmt.Errorf("invalid test run timeout"))
			}
			timeout = time.Duration(seconds * float64(time.Second))
		}
	}
	if timeout <= 0 {
		return fail(fmt.Errorf("missing fixed test run timeout"))
	}
	env := append(processEnvironment(caller), "PQL_SUITE_SCALE="+strconv.Itoa(scale), "PQL_SUITE_PROVENANCE_DIR="+provDir)
	host, err := deps.Host(processEnvironment(caller))
	if err != nil {
		return fail(err)
	}
	log := evidenceLog{LogVersion: "1", SpecVersion: kitpath.CertifiedVersion, Host: host, Commit: o.TestedCommit, Manifest: o.ManifestSHA256, Subject: o.SubjectSHA256, Computation: o.ComputationSHA256, Scale: scale, TreeClean: o.TreeClean, Unknown: []unknownEntry{}, Tests: []loggedTest{}, Binaries: []binaryProvenance{}}
	pin, err := os.ReadFile(filepath.Join(root, ".go-version"))
	if err != nil {
		return fail(err)
	}
	requirements, err := os.ReadFile(filepath.Join(root, "scripts/suite-requirements.txt"))
	if err != nil {
		return fail(err)
	}
	log.Requirements = digest(requirements)
	catalog, err := confine.LoadCensusCatalog(filepath.Join(root, kitpath.Certified, "census/catalog.json"), os.ReadFile)
	if err != nil {
		return fail(err)
	}
	known := map[string]bool{}
	for _, e := range catalog.Entries {
		known[e.Operation] = true
	}
	unknown := map[unknownEntry]bool{}
	recordOutput := func(output string) error {
		for _, line := range strings.Split(output, "\n") {
			if !strings.HasPrefix(line, "pql-census-unknown: ") {
				continue
			}
			fields := strings.Fields(strings.TrimPrefix(line, "pql-census-unknown: "))
			if len(fields) != 2 || !known[fields[1]] || fields[0] != "subject" && fields[0] != "computation" {
				return fmt.Errorf("invalid census unknown entry")
			}
			unknown[unknownEntry{Operation: fields[1], Profile: fields[0]}] = true
		}
		return nil
	}
	self, ok := deps.Self()
	if !ok {
		return fail(fmt.Errorf("runner build information unavailable"))
	}
	selfRole, err := roleForBuild(self, o.Manifest)
	if err != nil {
		return fail(err)
	}
	p, err := provenance(self, selfRole)
	if err != nil {
		return fail(err)
	}
	log.Binaries = append(log.Binaries, p)
	census, censusFound := suiteTest{}, false
	for _, test := range o.Manifest.Tests {
		if test.ID == "confinement-census" {
			census, censusFound = test, true
		}
	}
	binaries := map[string]string{}
	recorded := map[string]bool{}
	for i, test := range o.Manifest.Tests {
		tags := []string{}
		for _, r := range o.Manifest.Roles {
			if r.Name == test.Role {
				tags = r.TagSets[0]
			}
		}
		key := test.Package + "\x00" + strings.Join(tags, ",")
		binary, exists := binaries[key]
		if !exists {
			binary = filepath.Join(work, "test-"+strconv.Itoa(len(binaries)))
			if err := deps.Build(root, test.Package, strings.Join(tags, ","), binary, env); err != nil {
				return fail(fmt.Errorf("test binary build failed"))
			}
			binaries[key] = binary
		}
		info, err := deps.Info(binary)
		if err != nil {
			return fail(fmt.Errorf("test build information unavailable"))
		}
		testInfo := *info
		testInfo.Path = strings.TrimSuffix(info.Path, ".test")
		actualRole, err := roleForBuild(&testInfo, o.Manifest)
		if err != nil {
			return fail(err)
		}
		p, err := provenance(info, actualRole)
		if err != nil {
			return fail(err)
		}
		if !recorded[key+"\x00"+test.Role] {
			log.Binaries = append(log.Binaries, p)
			recorded[key+"\x00"+test.Role] = true
		}
		runs := make([]string, test.Runs)
		for j := range runs {
			data, runErr := deps.Run(root, binary, test.Package, test.Test, env, timeout)
			var output func(string) error
			if censusFound && test.ID == census.ID {
				output = recordOutput
			}
			result, err := readRun(bytes.NewReader(data), test.Test, output)
			if err != nil {
				return fail(fmt.Errorf("invalid test event stream"))
			}
			if runErr != nil && result == "passed" {
				result = "failed"
			}
			runs[j] = result
		}
		o.Tests[i] = summarizeRuns(test.ID, runs)
	}
	if !censusFound {
		invalidate(o)
	}
	// Catalog order, then profile order, is independent of process output order.
	for _, entry := range catalog.Entries {
		for _, profile := range []string{"subject", "computation"} {
			u := unknownEntry{Operation: entry.Operation, Profile: profile}
			if unknown[u] {
				log.Unknown = append(log.Unknown, u)
			}
		}
	}
	entries, err := os.ReadDir(provDir)
	if err != nil {
		return fail(err)
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			return fail(fmt.Errorf("invalid provenance file"))
		}
		data, err := os.ReadFile(filepath.Join(provDir, entry.Name()))
		if err != nil {
			return fail(err)
		}
		var info debug.BuildInfo
		if err := json.Unmarshal(data, &info); err != nil {
			return fail(fmt.Errorf("invalid build information"))
		}
		role, err := roleForBuild(&info, o.Manifest)
		if err != nil {
			return fail(err)
		}
		p, err := provenance(&info, role)
		if err != nil {
			return fail(err)
		}
		log.Binaries = append(log.Binaries, p)
	}
	if !checkProvenance(log.Binaries, o.Manifest, strings.TrimSpace(string(pin)), host.Arch, o.TestedCommit) {
		invalidate(o)
	}

	for i, test := range o.Tests {
		log.Tests = append(log.Tests, loggedTest{test.ID, test.Result, test.PassingRuns, o.Manifest.Tests[i].Runs})
	}
	return publishEvidence(root, out, &log, o, deps.Now())
}

func publishEvidence(root, out string, log *evidenceLog, o *outcome, now time.Time) error {
	fail := func(err error) error { invalidate(o); return err }
	data, err := json.Marshal(log)
	if err != nil {
		return fail(err)
	}
	data = append(data, '\n')
	if len(data) > 1<<20 {
		return fail(fmt.Errorf("evidence log exceeds size bound"))
	}
	schema, err := os.ReadFile(filepath.Join(root, kitpath.Certified, "schema/promotion-log.schema.json"))
	if err != nil {
		return fail(err)
	}
	if err := validateDocument(schema, data); err != nil {
		return fail(err)
	}
	passed := len(o.Tests) > 0 && len(log.Unknown) == 0
	for _, test := range o.Tests {
		passed = passed && test.Result == "passed"
	}
	var entry []byte
	if passed {
		entry, err = json.Marshal(map[string]string{"kind": "promotion", "spec_version": kitpath.CertifiedVersion, "release": log.Host.Version, "build": log.Host.Build, "arch": log.Host.Arch, "tested_commit": log.Commit, "manifest_sha256": log.Manifest, "subject_profile_sha256": log.Subject, "computation_profile_sha256": log.Computation, "evidence_sha256": digest(data), "date": now.UTC().Format("2006-01-02")})
		if err != nil {
			return fail(err)
		}
		entry = append(entry, '\n')
		schema, err = os.ReadFile(filepath.Join(root, kitpath.Certified, "schema/named-list.schema.json"))
		if err != nil {
			return fail(err)
		}
		if err := validateDocument(schema, entry); err != nil {
			return fail(err)
		}
	}
	// A fresh directory prevents a failed rerun from leaving an older promotion.
	if err := os.Mkdir(out, 0700); err != nil {
		return fail(fmt.Errorf("evidence output directory must be new"))
	}
	if err := os.WriteFile(filepath.Join(out, "promotion-log.json"), data, 0600); err != nil {
		return fail(err)
	}
	if passed {
		return os.WriteFile(filepath.Join(out, "promotion-entry.jsonl"), entry, 0600)
	}
	return fmt.Errorf("suite did not pass")
}
