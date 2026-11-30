package confine

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func resolverFixture() Resolver {
	sub := subject.File{
		"commands": plan.Array{plan.Object{"words": plan.Array{}}, plan.Object{"words": plan.Array{"account"}}},
		"offline": plan.Array{
			plan.Object{"applies_to": plan.Array{plan.Array{"account"}}, "args": plan.Array{"--offline"}, "env": plan.Object{"Z": "last"}},
			plan.Object{"applies_to": plan.Array{plan.Array{}}, "args": plan.Array{"--bare"}, "env": plan.Object{"BARE": "bare_value"}},
			plan.Object{"applies_to": plan.Array{plan.Array{"account"}}, "args": plan.Array{"--second"}, "env": plan.Object{"A": "first"}},
		},
	}
	comp := plan.Object{"argv": plan.Array{"computations/value", "{SEED}/data", "{SUBJECT_DIR}/declared", "{CAPTURE:first}"}, "files": plan.Object{"computations/value": "digest", "declared": "digest"}}
	ch := plan.Check{ID: "check", Seed: []plan.Entry{{Path: "data"}, {Path: "directory", Directory: true}}, Preimage: plan.Object{"expected": plan.Object{"computation": comp}}}
	return Resolver{Planned: grade.Planned{Subject: sub, Plan: plan.Plan{SubjectDirectory: "/subject", Checks: []plan.Check{ch}}, SeedDirectory: "/canonical/seed", Executables: map[string]grade.Executable{"computations/value": {Path: "/subject/canonical/value", Digest: "digest"}}, DeclaredFiles: map[string]string{"computations/value": "/subject/canonical/value", "declared": "/subject/canonical/declared"}}, Computation: Invocation{Computation: true, Env: []string{"WRONG=value"}}}
}
func TestPR16ResolverSubject(t *testing.T) {
	// QS7, QA4: key ordering, merged literal values, and discovery's empty declarations.
	r := resolverFixture()
	for _, row := range []struct {
		name               string
		words, args, env   plan.Array
		wantWords, wantEnv []string
	}{
		{"Account", plan.Array{"account", "--json"}, plan.Array{"--offline", "--second"}, plan.Array{"A", "Z"}, []string{"account", "--json", "--offline", "--second"}, []string{"A=first", "Z=last"}},
		{"Discovery", plan.Array{"account", "--help"}, plan.Array{}, plan.Array{}, []string{"account", "--help"}, nil},
		{"Bare", plan.Array{}, plan.Array{"--bare"}, plan.Array{"BARE"}, []string{"--bare"}, []string{"BARE=bare_value"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			inv, err := r.Resolve(observe.Key{"words": row.words, "offline_args": row.args, "env": row.env}, observe.Spec{HomePath: "/home"})
			if err != nil || !reflect.DeepEqual(inv.Words, row.wantWords) || !reflect.DeepEqual(inv.Env, row.wantEnv) || inv.Directory != "/home" {
				t.Fatalf("resolution %+v %v", inv, err)
			}
		})
	}
	key := observe.Key{"words": plan.Array{"account"}, "offline_args": plan.Array{}, "env": plan.Array{"A"}}
	if _, err := r.Resolve(key, observe.Spec{}); err != nil {
		t.Fatal("positive env control", err)
	}
	key["env"] = plan.Array{"BARE"}
	_, err := r.Resolve(key, observe.Spec{})
	var bareFault *grade.Error
	if !errors.As(err, &bareFault) || bareFault.Cause != "missing environment value BARE" {
		t.Fatalf("bare setting leaked: %v", err)
	}
	key["env"] = plan.Array{"MISSING"}
	_, err = r.Resolve(key, observe.Spec{})
	var fault *grade.Error
	if !errors.As(err, &fault) || fault.Code != 70 || fault.Rule != "QA4" || fault.Cause != "missing environment value MISSING" {
		t.Fatalf("wrong refusal %v", err)
	}
}
func TestPR16ResolverComputation(t *testing.T) {
	// QA4, QH12, QH16: planned canonical files, single-pass tokens, captures, and no declarations.
	for _, row := range []struct {
		name, seed          string
		system              bool
		want                []string
		declared, seedFiles []string
	}{
		{"SeedAndCapture", "/canonical/seed", false, []string{"/canonical/seed/data", "/subject/declared", "/scratch/capture"}, []string{"/subject/canonical/declared", "/subject/canonical/value"}, []string{"/canonical/seed/data"}},
		{"InsertedToken", "/canonical/{SUBJECT_DIR}", false, []string{"/canonical/{SUBJECT_DIR}/data", "/subject/declared", "/scratch/capture"}, []string{"/subject/canonical/declared", "/subject/canonical/value"}, []string{"/canonical/{SUBJECT_DIR}/data"}},
		{"NoSeed", "", false, []string{"literal", "/subject/declared", "/scratch/capture"}, []string{"/subject/canonical/declared", "/subject/canonical/value"}, nil},
		{"SystemInPlace", "/canonical/seed", true, []string{"/canonical/seed/data", "/subject/declared", "/scratch/capture"}, []string{"/subject/canonical/declared"}, []string{"/canonical/seed/data"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			r := resolverFixture()
			r.Planned.SeedDirectory = row.seed
			expected, ok := r.Planned.Plan.Checks[0].Preimage["expected"].(plan.Object)
			if !ok {
				t.Fatal("expected is not an object")
			}
			comp, ok := expected["computation"].(plan.Object)
			if !ok {
				t.Fatal("computation is not an object")
			}
			argv, ok := comp["argv"].(plan.Array)
			if !ok {
				t.Fatal("argv is not an array")
			}
			if row.seed == "" {
				argv[1] = "literal"
			}
			executable := "/subject/canonical/value"
			if row.system {
				argv[0] = "/usr/bin/nosuch/tool"
				files, ok := comp["files"].(plan.Object)
				if !ok {
					t.Fatal("files is not an object")
				}
				delete(files, "computations/value")
				executable = "/usr/bin/nosuch/tool"
			}
			inv, err := r.Resolve(observe.Key{"computation": argv}, observe.Spec{CheckID: "check", HomePath: "/scratch", CapturePaths: map[string]string{"first": "/scratch/capture"}})
			if err != nil || inv.Executable != executable || !inv.Computation || inv.Directory != "/scratch" || len(inv.Env) != 0 || !reflect.DeepEqual(inv.Words, row.want) || !reflect.DeepEqual(inv.Paths.Declared, row.declared) || !reflect.DeepEqual(inv.Paths.Seed, row.seedFiles) {
				t.Fatalf("computation %+v err %v", inv, err)
			}
		})
	}
}
func TestPR16ParameterAssembly(t *testing.T) {
	// QH17, QH11: the call site pins the real subject and its actual private copy.
	p := grade.Planned{Binary: grade.Executable{Path: "/subject/canonical/binary", Digest: "planned"}}
	got := AssembleParameters(p, true, "/controls", "/volume", "/home", "/copies/launcher", "/copies/computation", "/copies/subject", "/absent")
	want := map[string]string{
		"ROOT": "/", "RUNTIME": "/System/Volumes/Preboot/Cryptexes", "VOLUME": "/volume", "HOME": "/home",
		"LAUNCHER": "/copies/launcher", "BIN": "/copies/computation", "LAUNCHER_PARENT": "/copies", "BIN_PARENT": "/copies",
		"TRACE_DEVICE": "/dev/dtracehelper", "NULL_DEVICE": "/dev/null", "RANDOM_DEVICE": "/dev/urandom", "ZERO_DEVICE": "/dev/zero",
		"STDOUT_DEVICE": "/dev/fd/1", "STDERR_DEVICE": "/dev/fd/2", "ZONEFILE": "/usr/share/zoneinfo/UTC", "ZONE_RULES": "/usr/share/zoneinfo/posixrules",
		"SERVICES": "/private/etc/services", "PROTOCOLS": "/private/etc/protocols", "PLANTED": "/absent",
		"BIN_DIR": "/bin", "USR_BIN_DIR": "/usr/bin", "TTY_DEVICE": "/dev/tty", "SUBJECT": "/subject/canonical/binary", "SUBJECT_COPY": "/copies/subject",
	}
	if !reflect.DeepEqual(got.Values, want) {
		t.Fatalf("got %v want %v", got.Values, want)
	}
	delete(want, "BIN_DIR")
	delete(want, "USR_BIN_DIR")
	delete(want, "TTY_DEVICE")
	delete(want, "SUBJECT")
	delete(want, "SUBJECT_COPY")
	got = AssembleParameters(p, false, "/controls", "/volume", "/home", "/copies/launcher", "/copies/computation", "/copies/subject", "/absent")
	if !reflect.DeepEqual(got.Values, want) {
		t.Fatalf("subject parameters %v", got.Values)
	}
}
func TestPR16PlaceholderPlan(t *testing.T) {
	// QS5, QH17: a placeholder requests no subject copy; controls get a reserved stand-in.
	real := PlanCopies(grade.Planned{Binary: grade.Executable{Path: "/binary"}}, "/controls", "/copy")
	if real != (CopyPlan{SubjectSource: "/binary", SubjectParameter: "/binary", SubjectCopyParameter: "/copy"}) {
		t.Fatal(real)
	}
	absent := PlanCopies(grade.Planned{}, "/controls", "/copy")
	if absent != (CopyPlan{SubjectParameter: "/controls/SUBJECT", SubjectCopyParameter: "/controls/SUBJECT"}) {
		t.Fatal(absent)
	}
	got := AssembleParameters(grade.Planned{}, true, "/controls", "/volume", "/home", "/launcher", "/computation", "/copy", "/absent")
	if got.Values["SUBJECT"] != "/controls/SUBJECT" || got.Values["SUBJECT_COPY"] != "/controls/SUBJECT" {
		t.Fatal(got)
	}
}
func TestPR16Digest(t *testing.T) {
	// QH8: a copied executable must match the planned digest, including at creation.
	for _, row := range []struct {
		name, planned, copied string
		want                  bool
	}{
		{"Same", "planned", "planned", true}, {"Changed", "planned", "changed", false}, {"Missing", "", "", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			if PlannedDigestMatches(row.planned, row.copied) != row.want {
				t.Fatal(row)
			}
		})
	}
}
func TestPR16SecondGuard(t *testing.T) {
	// QO1, QO4, QH9, QH8: all required facts; calibration and timing do not gate observations.
	base := observe.Controls{SubjectVariant: observe.VariantResult{Applied: true}, ComputationVariant: observe.VariantResult{Applied: true}, ConfinementApplied: true, SelfTestPassed: true, PrivateCopyUnchanged: true, KnownFastWithin: true, ReadCalibrationMoved: true}
	if !controlsPermitObservation(base) {
		t.Fatal("positive control refused")
	}
	for _, row := range []struct {
		name   string
		change func(*observe.Controls)
		want   bool
	}{
		{"SubjectVariant", func(c *observe.Controls) { c.SubjectVariant.Applied = false }, false},
		{"ComputationVariant", func(c *observe.Controls) { c.ComputationVariant.Applied = false }, false},
		{"Confinement", func(c *observe.Controls) { c.ConfinementApplied = false }, false},
		{"SelfTest", func(c *observe.Controls) { c.SelfTestPassed = false }, false},
		{"Copy", func(c *observe.Controls) { c.PrivateCopyUnchanged = false }, false},
		{"Timing", func(c *observe.Controls) { c.KnownFastWithin = false }, true},
		{"Calibration", func(c *observe.Controls) { c.ReadCalibrationMoved = false }, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := base
			row.change(&c)
			if controlsPermitObservation(c) != row.want {
				t.Fatal(c)
			}
		})
	}
}
func TestPR16Architecture(t *testing.T) {
	// QH9, QO1: unsupported architectures fail the self-test; unrelated engine errors propagate.
	if err := SelfTestArchitecture("arm64"); err != nil {
		t.Fatal(err)
	}
	err := SelfTestArchitecture("amd64")
	var unsupported *ErrSelfTestUnsupported
	if !errors.As(err, &unsupported) || unsupported.Architecture != "amd64" {
		t.Fatalf("wrong architecture error %v", err)
	}
	c, err := ApplySelfTestError(observe.Controls{SelfTestPassed: true, SubjectVariant: observe.VariantResult{Applied: true}, ComputationVariant: observe.VariantResult{Applied: true}}, err)
	if err != nil || c.SelfTestPassed || !c.ComputationVariant.Applied {
		t.Fatalf("unsupported mapping %+v %v", c, err)
	}
	fault := errors.New("workspace cannot be written")
	_, err = ApplySelfTestError(observe.Controls{}, fault)
	if !errors.Is(err, fault) {
		t.Fatal(err)
	}
}

func TestPR16ResolverRawSystemPaths(t *testing.T) {
	// QA4, E-55: normalize only the executable, preserving raw argv for identity.
	for _, raw := range []string{"/usr/bin/./true", "/usr/bin//true"} {
		r := resolverFixture()
		argv := plan.Array{raw}
		r.Planned.Plan.Checks[0].Preimage = plan.Object{"expected": plan.Object{"computation": plan.Object{"argv": argv, "files": plan.Object{}}}}
		inv, err := r.Resolve(observe.Key{"computation": argv}, observe.Spec{CheckID: "check"})
		if err != nil || inv.Executable != "/usr/bin/true" || argv[0] != raw {
			t.Fatalf("%q: %+v %v", raw, inv, err)
		}
	}
}
func TestPR16ResolverRescanCycle(t *testing.T) {
	// QA4: inserted text is never scanned, regardless of substitution order.
	r := resolverFixture()
	r.Planned.SeedDirectory = "/seed/{SUBJECT_DIR}"
	r.Planned.Plan.SubjectDirectory = "/subject/{CAPTURE:first}"
	argv := plan.Array{"computations/value", "{SEED}", "{SUBJECT_DIR}", "{CAPTURE:first}"}
	r.Planned.Plan.Checks[0].Preimage = plan.Object{"expected": plan.Object{"computation": plan.Object{"argv": argv, "files": plan.Object{}}}}
	inv, err := r.Resolve(observe.Key{"computation": argv}, observe.Spec{CheckID: "check", CapturePaths: map[string]string{"first": "/capture/{SEED}"}})
	want := []string{"/seed/{SUBJECT_DIR}", "/subject/{CAPTURE:first}", "/capture/{SEED}"}
	if err != nil || !reflect.DeepEqual(inv.Words, want) {
		t.Fatalf("words %q err %v", inv.Words, err)
	}
	if filepath.Clean(inv.Executable) != "/subject/canonical/value" {
		t.Fatal(inv.Executable)
	}
}
