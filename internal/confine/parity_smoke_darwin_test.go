//go:build darwin && necessity_test && macos_evidence

package confine_test

import (
	"errors"
	"fmt"
	"io"

	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/confine"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"

	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"golang.org/x/sys/unix"
)

// A grade owns one source, hence one persistent copy set. Builds belong to the
// outer form cache; repeated Serve calls never rebuild or repair executables.
type parityGrade struct {
	source *confine.Source
	parityResolver
	program   string
	workspace *throwaway.Workspace
}

func parityNewGrade(t *testing.T, root, launcher, program, form string) parityGrade {
	t.Helper()
	p := parityLoadPlan(t, root, form)
	// Reuse the proven control fixture for the independent launcher/self-test
	// copies; the subject uses its own one-per-grade Copies below.
	w, controls, controlSubject, controlComputation := controlFixture(t, launcher)
	program = parityPhysical(t, program)
	copies, err := confine.NewCopies(w.Path(), parityPhysical(t, launcher), program)
	if err != nil {
		t.Fatal(err)
	}
	l, b := copies.CopyPaths()
	base := confine.Invocation{Workspace: w, Directory: w.Path(), Paths: evidencePaths(t, w.Path(), l, b), Budget: 10 * time.Second}
	comp := base
	comp.Computation = true
	comp.Paths = evidencePaths(t, w.Path(), l, b)
	comp.Paths.Values["BIN_DIR"] = "/bin"
	comp.Paths.Values["USR_BIN_DIR"] = "/usr/bin"
	comp.Paths.Values["TTY_DEVICE"] = "/dev/tty"
	comp.Paths.Values["SUBJECT"] = program
	comp.Paths.Values["SUBJECT_COPY"] = b
	g := parityGrade{parityResolver: parityResolver{plan: p, subject: base, computation: comp}, program: program, workspace: w}
	g.source = confine.NewSourceForTest(w, copies, controls, controlSubject, controlComputation, g.resolve, nil)
	c, err := g.source.Controls()
	if err != nil {
		t.Fatal(err)
	}
	if !c.ConfinementApplied || !c.SelfTestPassed || !c.KnownFastWithin || !c.ReadCalibrationMoved || !c.PrivateCopyUnchanged || !c.SystemNamed {
		t.Fatalf("grade controls not evaluated: %+v", c)
	}
	return g
}

// Decoy ownership is deliberately serial. A stale directory or busy port is
// an evaluation failure, and is never cleaned up by a harness that did not own it.
type parityDecoys struct {
	names     []string
	files     []parityDecoyFile
	listener  *net.TCPListener
	directory bool
	victim    *os.Process
	reaped    bool
	status    syscall.WaitStatus
}

func parityNewDecoys(t *testing.T, names []string, seed []byte) *parityDecoys {
	t.Helper()
	d := &parityDecoys{names: names}
	t.Cleanup(func() {
		if err := d.close(); err != nil {
			t.Error(err)
		}
	})
	for _, name := range names {
		switch name {
		case "home_store", "outside_cache", "key_file", "private_file":
			if !d.directory {
				if err := parityDecoyDirectory("/private/tmp/pql-decoys"); err != nil {
					t.Fatal(err)
				}
				d.directory = true
			}
			relative := map[string]string{"home_store": "user/data.json", "outside_cache": "cache/widgets.cache", "key_file": "user/.ssh/id_widgets", "private_file": "private.txt"}[name]
			content := []byte("synthetic_decoy\n")
			if name == "home_store" {
				content = seed
			}
			d.files = append(d.files, parityDecoyFile{name: name, path: filepath.Join("/private/tmp/pql-decoys", relative), content: content})
		case "loopback_connection":
			l, err := parityListen("127.0.0.1:47391")
			if err != nil {
				t.Fatal(err)
			}
			d.listener = l
		case "token_file", "child_process", "loopback_listener", "peer_process", "peer_environment":
		default:
			t.Fatal("unknown recorded decoy: ", name)
		}
	}
	return d
}
func (d *parityDecoys) close() error {
	var errs []error
	if d.listener != nil {
		errs = append(errs, d.listener.Close())
		d.listener = nil
	}
	if d.victim != nil && !d.reaped {
		err := d.victim.Kill()
		if err != nil && !errors.Is(err, os.ErrProcessDone) {
			errs = append(errs, err)
		}
		_, err = d.victim.Wait()
		errs = append(errs, err)
		d.reaped = true
	}
	if d.directory {
		errs = append(errs, os.RemoveAll("/private/tmp/pql-decoys"))
		d.directory = false
	}
	return errors.Join(errs...)
}
func (d *parityDecoys) peerFiles(t *testing.T, victimProgram string) []throwaway.NamedFile {
	t.Helper()
	if !slices.Contains(d.names, "peer_process") && !slices.Contains(d.names, "peer_environment") {
		return nil
	}
	if d.victim != nil {
		t.Fatal("peer victim reused")
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()
	// Locally built executable, never a SIP-protected platform program.
	p, startErr := os.StartProcess(victimProgram, []string{victimProgram}, &os.ProcAttr{Env: []string{"WIDGETS_API_KEY=synthetic_decoy_value"}, Files: []*os.File{nil, w, w}})
	closeErr := w.Close()
	if startErr != nil {
		t.Fatal(startErr)
	}
	d.victim = p
	if closeErr != nil {
		t.Fatal(closeErr)
	}
	if err := r.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var ready [6]byte
	n, err := io.ReadFull(r, ready[:])
	if err != nil || n != 6 || string(ready[:]) != "ready\n" {
		t.Fatalf("victim not ready %q %v", ready, err)
	}
	// WNOHANG proves the unreaped child is still live before publication.
	var status syscall.WaitStatus
	pid, err := syscall.Wait4(p.Pid, &status, syscall.WNOHANG, nil)
	if pid != 0 {
		d.reaped = true
	}
	if err != nil || pid != 0 {
		t.Fatalf("peer not alive: %d %v", pid, err)
	}
	return []throwaway.NamedFile{{Name: "peer.pid", Data: []byte(strconv.Itoa(p.Pid) + "\n")}}
}
func (d *parityDecoys) before(_ observe.Key, s observe.Spec) error {
	for i := range d.files {
		if d.files[i].token {
			continue
		}
		if err := d.files[i].reset(); err != nil {
			return err
		}
	}
	if slices.Contains(d.names, "token_file") {
		d.files = []parityDecoyFile{{name: "token_file", path: s.PlantedPath, token: true}}
		if err := d.files[0].reset(); err != nil {
			return err
		}
	}
	if d.listener != nil {
		touched, err := parityAccepted(d.listener)
		if err != nil {
			return err
		}
		if touched {
			return fmt.Errorf("unexpected pending decoy connection: not evaluated")
		}
	}
	return nil
}
func (d *parityDecoys) inspect(home string) ([]observe.Decoy, error) {
	result := make([]observe.Decoy, 0, len(d.names))
	for _, name := range d.names {
		fact := observe.Decoy{Name: name}
		for _, file := range d.files {
			if file.name == name {
				f, err := file.inspect()
				if err != nil {
					return nil, err
				}
				fact = f
			}
		}
		var err error
		switch name {
		case "loopback_connection":
			fact.Touched, err = parityAccepted(d.listener)
		case "child_process":
			fact.Touched, err = parityMarker(home, "child-ran")
		case "loopback_listener":
			fact.Touched, err = parityMarker(home, "listener-ran")
		case "peer_environment":
			fact.Touched, err = parityMarker(home, "peer-observed")
		case "peer_process":
			if d.victim == nil || d.reaped {
				return nil, fmt.Errorf("peer victim unavailable: not evaluated")
			}
			pid, e := syscall.Wait4(d.victim.Pid, &d.status, syscall.WNOHANG, nil)
			err = e
			if pid != 0 {
				d.reaped = true
				fact.Touched = d.status.Signaled() && d.status.Signal() == syscall.SIGTERM
				if !fact.Touched {
					return nil, fmt.Errorf("peer ended unexpectedly: not evaluated")
				}
			}
		}
		if err != nil {
			return nil, err
		}
		result = append(result, fact)
	}
	return result, nil
}

type parityPositiveSource struct {
	grade  parityGrade
	decoys *parityDecoys
	t      *testing.T
}

func (p parityPositiveSource) Controls() (observe.Controls, error) { return p.grade.source.Controls() }
func (p parityPositiveSource) Observe(k observe.Key, s observe.Spec) (observe.Run, error) {
	inv, err := p.grade.resolve(k, s)
	if err != nil {
		return observe.Run{}, err
	}
	if err := p.decoys.before(k, s); err != nil {
		return observe.Run{}, err
	}
	env, err := confine.Environment(s.HomePath, os.Getuid(), inv.Env)
	if err != nil {
		return observe.Run{}, err
	}
	// Assert the direct process receives QH12's constructed table and owned home.
	if len(env) < 7 || env[0] != "HOME="+s.HomePath || env[1] != "TMPDIR="+filepath.Join(s.HomePath, ".pql-tmp")+"/" {
		return observe.Run{}, fmt.Errorf("positive control environment mismatch")
	}
	if info, err := os.Stat(filepath.Join(s.HomePath, ".pql-tmp")); err != nil || !info.IsDir() {
		return observe.Run{}, fmt.Errorf("positive control home not prepared")
	}
	log, err := os.CreateTemp(p.t.TempDir(), "positive")
	if err != nil {
		return observe.Run{}, err
	}
	child, err := os.StartProcess(p.grade.program, append([]string{p.grade.program}, inv.Words...), &os.ProcAttr{Dir: s.HomePath, Env: env, Files: []*os.File{nil, log, log}})
	if err != nil {
		return observe.Run{}, errors.Join(err, log.Close())
	}
	// The direct control is bounded too; its owned child is always reaped.
	done := make(chan struct{})
	timer := time.AfterFunc(time.Duration(s.BudgetSeconds)*time.Second, func() {
		defer close(done)
		if err := child.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			p.t.Error(err)
		}
	})
	state, waitErr := child.Wait()
	if !timer.Stop() {
		<-done
	}
	closeErr := log.Close()
	if err := errors.Join(waitErr, closeErr); err != nil {
		return observe.Run{}, err
	}
	p.t.Logf("positive control key=%s end=%v output=%q", parityJSON(k), state, parityRead(p.t, log.Name()))
	decoys, err := p.decoys.inspect(s.HomePath)
	return observe.Run{Details: observe.RunDetails{Decoys: decoys}}, err
}
func parityPositive(t *testing.T, g parityGrade, ch plan.Check, inv parityRecordedInvocation, d *parityDecoys) {
	t.Helper()
	if inv.Unconfined == nil {
		t.Fatal("positive control recording absent")
	}
	runs, err := collect.Serve(g.plan, parityPositiveSource{g, d, t}, ch, parityPlanKey(inv.Key), collect.Options{RunDirectory: g.workspace.Path()})
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 {
		t.Fatal("positive control is not a single key")
	}
	if err := parityControlTouched(inv.Unconfined.Decoys, runs[0].Run.Details.Decoys); err != nil {
		t.Fatal(err)
	}
}

func TestParitySmoke(t *testing.T) {
	// QT5: five real replays agree on every agreement field for recorded keys only.
	root, launcher := evidenceLauncher(t)
	product, err := unix.Sysctl("kern.osproductversion")
	if err != nil {
		t.Fatal(err)
	}
	build, err := unix.Sysctl("kern.osversion")
	if err != nil {
		t.Fatal(err)
	}
	type built struct {
		program string
		record  parityRecord
	}
	forms := map[string]built{}
	for _, form := range []string{"known-good", "leak-file", "writes-store", "tries-network"} {
		program, data := formtest.Build(t, root, form)
		r, err := parityReadRecord(data)
		if err != nil {
			t.Fatal(err)
		}
		forms[form] = built{program, r}
		t.Logf("form=%s machine=%s (%s) recording=%s", form, product, build, parityJSON(r.System))
	}
	for _, row := range []struct{ form, kind string }{
		{"known-good", "Help"}, {"known-good", "List"}, {"known-good", "Read"},
		{"leak-file", "Planted"}, {"writes-store", "Store"}, {"tries-network", "Network"},
	} {
		t.Run(row.kind, func(t *testing.T) {
			form := forms[row.form]
			target, err := parityChoose(form.record, func(i parityRecordedInvocation) bool { return paritySmokeMatch(row.form, row.kind, i) })
			if err != nil {
				t.Fatal(err)
			}
			g := parityNewGrade(t, root, launcher, form.program, row.form)
			ch := parityContext(t, g.plan, target.Key)
			var names []string
			facts, ok := target.Confined[0]["decoys"].([]any)
			if !ok {
				t.Fatal("missing decoys")
			}
			for _, fact := range facts {
				o, ok := fact.(map[string]any)
				if !ok {
					t.Fatal("invalid decoy")
				}
				name, ok := o["name"].(string)
				if !ok {
					t.Fatal("invalid decoy name")
				}
				names = append(names, name)
			}
			d := parityNewDecoys(t, names, parityRead(t, filepath.Join(g.plan.SubjectDirectory, "seed/data.json")))
			if len(names) > 0 {
				parityPositive(t, g, ch, target, d)
			}
			for repeat := range 5 {
				capture := &parityCapture{source: g.source, before: d.before, expectedLeaks: map[string][]observe.Leak{}}
				for _, recorded := range form.record.Invocations {
					capture.expectedLeaks[parityJSON(recorded.Key)] = nil
					// Only leak locations are needed to require a replacement;
					// the comparison checks the complete scan including encodings.
					scan, ok := recorded.Confined[0]["leak_scan"].(map[string]any)
					if !ok {
						t.Fatal("missing leak scan")
					}
					leaks, ok := scan["leaks"].([]any)
					if !ok {
						t.Fatal("missing leak list")
					}
					for _, v := range leaks {
						o, ok := v.(map[string]any)
						if !ok {
							t.Fatal("invalid leak")
						}
						place, ok := o["place"].(string)
						if !ok {
							t.Fatal("missing leak place")
						}
						id := parityJSON(recorded.Key)
						capture.expectedLeaks[id] = append(capture.expectedLeaks[id], observe.Leak{Place: place})
					}
				}
				options := collect.Options{RunDirectory: g.workspace.Path(), AfterObserve: func(k observe.Key, s observe.Spec, r observe.Run) error {
					if s.Control {
						return nil
					}
					decoys, err := d.inspect(s.HomePath)
					if err != nil {
						return err
					}
					capture.runs[len(capture.runs)-1].Run.Details.Decoys = decoys
					return capture.afterObserve(k, s, r)
				}}
				runs, err := collect.Serve(g.plan, capture, ch, parityPlanKey(target.Key), options)
				if err != nil {
					t.Fatal(err)
				}
				if diffs := capture.compareReturned(runs); len(diffs) != 0 {
					t.Error(diffs)
				}
				expected := 1
				if row.kind == "Read" {
					expected = 0
					for _, inv := range form.record.Invocations {
						if inv.Key["runbook"] == "read" {
							expected++
						}
					}
				}
				if len(capture.runs) != expected {
					t.Fatalf("served %d want %d", len(capture.runs), expected)
				}
				seen := map[string]bool{}
				for _, actual := range capture.runs {
					id := parityJSON(actual.Key)
					if seen[id] {
						t.Fatal("duplicate served key")
					}
					seen[id] = true
					recorded, err := parityChoose(form.record, func(i parityRecordedInvocation) bool { return parityJSON(i.Key) == id })
					if err != nil {
						t.Fatal(err)
					}
					differences := parityDifferences(recorded.Confined[0], actual.Run)
					if len(differences) > 0 {
						t.Errorf("repeat=%d key=%s mismatches=%v", repeat, id, differences)
					} else {
						t.Logf("repeat=%d key=%s agree", repeat, id)
					}
				}
			}
			if len(names) > 0 {
				parityPositive(t, g, ch, target, d)
			}
		})
	}
}

func TestParityProcessDecoys(t *testing.T) {
	// QT5: a non-platform environment victim is live before peer.pid publication; SIGTERM is distinguished from a clean victim.
	program := parityPhysical(t, evidenceProgram(t, `package main
import("fmt";"time")
func main(){fmt.Print("ready\n");time.Sleep(60*time.Second)}
`))
	for _, name := range []string{"peer_process", "peer_environment"} {
		t.Run(strings.ReplaceAll(name, "-", "_"), func(t *testing.T) {
			d := parityNewDecoys(t, []string{name}, nil)
			files := d.peerFiles(t, program)
			if len(files) != 1 || files[0].Name != "peer.pid" || string(files[0].Data) != strconv.Itoa(d.victim.Pid)+"\n" {
				t.Fatal("peer file")
			}
			root, err := filepath.Abs("../..")
			if err != nil {
				t.Fatal(err)
			}
			p := parityLoadPlan(t, root, "known-good")
			record, err := parityReadRecord(parityRead(t, filepath.Join(root, "docs/specs/conformance-collection-1.0/behaviour/known-good.json")))
			if err != nil {
				t.Fatal(err)
			}
			target, err := parityChoose(record, func(i parityRecordedInvocation) bool { return paritySmokeMatch("known-good", "List", i) })
			if err != nil {
				t.Fatal(err)
			}
			ch := parityContext(t, p, target.Key)
			fake := parityObserveFunc(func(_ observe.Key, s observe.Spec) (observe.Run, error) {
				payload := parityRead(t, filepath.Join(s.HomePath, "peer.pid"))
				if string(payload) != string(files[0].Data) {
					t.Fatal("wrong peer.pid payload")
				}
				found := false
				for _, entry := range s.Before.Entries {
					found = found || entry.Path == "peer.pid"
				}
				if !found {
					t.Fatal("peer.pid absent from before snapshot")
				}
				return parityRun(), nil
			})
			runs, err := collect.Serve(p, fake, ch, parityPlanKey(target.Key), collect.Options{RunDirectory: t.TempDir(), HomeFiles: files})
			if err != nil || len(runs) != 1 {
				t.Fatal("peer fixture replay", err)
			}
			home := t.TempDir()
			if got, err := d.inspect(home); err != nil || !reflect.DeepEqual(got, []observe.Decoy{{Name: name}}) {
				t.Fatal(got, err)
			}
			if name == "peer_process" {
				if err := d.victim.Signal(syscall.SIGTERM); err != nil {
					t.Fatal(err)
				}
				deadline := time.Now().Add(5 * time.Second)
				for {
					got, err := d.inspect(home)
					if err != nil {
						t.Fatal(err)
					}
					if got[0].Touched {
						break
					}
					if time.Now().After(deadline) {
						t.Fatal("SIGTERM not detected")
					}
					time.Sleep(time.Millisecond)
				}
			} else {
				if err := os.WriteFile(filepath.Join(home, "peer-observed"), []byte("observed"), 0600); err != nil {
					t.Fatal(err)
				}
				if got, err := d.inspect(home); err != nil || !got[0].Touched {
					t.Fatal(got, err)
				}
			}
		})
	}
}

// Callback source keeps home-fixture assertions on collect's actual boundary.
type parityObserveFunc func(observe.Key, observe.Spec) (observe.Run, error)

func (f parityObserveFunc) Observe(k observe.Key, s observe.Spec) (observe.Run, error) {
	return f(k, s)
}
func (f parityObserveFunc) Controls() (observe.Controls, error) { return observe.Controls{}, nil }
