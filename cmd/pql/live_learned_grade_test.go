package main

import (
	"bytes"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

type learnedEndingSource struct {
	store   *livecapture.RelayStore
	masker  *livemask.Masker
	wrapped bool
}

func (s learnedEndingSource) Controls() (observe.Controls, error) { return observe.Controls{}, nil }
func (s learnedEndingSource) Invoke(observe.Key, observe.Spec, observe.LiveInput) (observe.Run, error) {
	for i := 0; i < 4096; i++ {
		s.masker.AddValue(fmt.Sprintf("value-%08d", i))
	}
	err := s.store.LearnedEnd()
	if s.wrapped {
		err = &relaywire.ClientFault{Err: err}
	}
	return observe.Run{}, err
}

func TestGradeRealLearnedEnd(t *testing.T) {
	for _, wrapped := range []bool{false, true} {
		t.Run(fmt.Sprint(wrapped), func(t *testing.T) {
			dir := t.TempDir()
			raw, err := os.ReadFile("../../" + kitpath.Current + "/cases/case-190/subject.json")
			if err != nil {
				t.Fatal(err)
			}
			sf, fault := subject.Parse(raw)
			if fault != nil {
				t.Fatal(fault)
			}
			sf["binary"], sf["seed"], sf["store"], sf["secret"], sf["bookkeeping"] = "subject", nil, nil, nil, strictjson.Array{}
			sf["commands"], sf["declared_count"] = strictjson.Array{}, strictjson.Number("0")
			live := liveObject(sf["live"])
			live["commands"], live["credentials"], live["runbooks"], live["config_paths"], live["mcp"], live["sync"] = strictjson.Array{}, strictjson.Array{}, strictjson.Array{}, strictjson.Array{}, "none", "none"
			path := filepath.Join(dir, "subject.json")
			if err := os.WriteFile(path, strictjson.Write(sf), 0600); err != nil {
				t.Fatal(err)
			}
			if err := testexecfile.WriteFile(filepath.Join(dir, "subject"), []byte("synthetic executable bytes"), 0700); err != nil {
				t.Fatal(err)
			}
			root := filepath.Join(dir, "store")
			written := 0
			var saved store.Record
			d := grade.Dependencies{IDs: func() (int, int) { return 1000, 1000 }, ReadStoreRoot: func() (string, error) { return root, nil }, StoreRoot: func() (string, error) { return root, nil }, Workspace: func() (*throwaway.Workspace, error) { return throwaway.BeginAt(filepath.Join(dir, "runs")) }, Stderr: io.Discard,
				LivePreflight: func(*throwaway.Workspace) (string, func() (bool, error), error) {
					return strings.Repeat("b", 64), func() (bool, error) { return false, nil }, nil
				},
				LiveGuard: func(subject.File) (grade.LiveHomeGuard, error) { return nil, nil },
				Write:     func(r store.Record) error { written++; saved = r; return nil },
				LiveSource: func(grade.Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
					m := livemask.New(nil, nil)
					s, e := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: m})
					if e != nil {
						return nil, nil, e
					}
					return learnedEndingSource{s, m, wrapped}, func() error { return nil }, nil
				}}
			o := grade.Options{Mode: plan.LiveMode, SubjectFile: path, Scope: []string{"conformance"}, PlanOnly: true, JSON: true}
			var output bytes.Buffer
			code, err := grade.Run(o, d, &output)
			if code != 6 || err != nil {
				t.Fatalf("plan: %d %v %s", code, err, output.String())
			}
			v, ok := strictjson.Read(output.Bytes(), strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
			if !ok {
				t.Fatal("invalid plan")
			}
			doc := liveObject(v)
			digest, e := plan.PlanDigest(doc)
			if e != nil {
				t.Fatal(e)
			}
			totals := liveObject(doc["totals"])
			o.PlanOnly = false
			o.Approve = fmt.Sprintf("%s:%v:%v:%s", digest, totals["calls"], totals["cost"], doc["nonce"])
			code, err = grade.Run(o, d, io.Discard)
			if code != 70 || err == nil || written != 1 {
				t.Fatalf("end: exit=%d records=%d err=%v", code, written, err)
			}
			causes := liveArray(saved.Live["causes"])
			if len(causes) != 6 {
				t.Fatal("missing undecided causes")
			}
			for _, c := range causes {
				want := "recording_bound"
				// The bare binary has no live.commands entry: QL12 decides at step 4.
				if liveObject(c)["check_id"] == "d6947ab0ebd8d24e7357990ad222b728734c2b8e571a8aaa799811ffa3ecd2cb" {
					want = "placeholder_unfilled"
				}
				if liveObject(c)["cause"] != want {
					t.Fatalf("cause: %v", c)
				}
			}
			if liveObject(saved.Live["summary"])["complete"] != false {
				t.Fatal("ended grade complete")
			}
		})
	}
}
