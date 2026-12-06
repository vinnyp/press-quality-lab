package decide

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strconv"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

// SyncSample is an in-memory invocation input. Only its digests are reportable.
type SyncSample struct{ KeyDigest, ValueDigest, Value string }

func syncDigest(raw []byte) string { h := sha256.Sum256(raw); return hex.EncodeToString(h[:]) }

func syncSeed(ch plan.Check, e Evidence) ([]byte, bool) {
	if object(object(ch.Preimage["parameters"])["seed_records"]) == nil {
		return []byte(`[]`), true
	}
	for _, inv := range e.Captures {
		if inv.Key["computation"] == nil {
			continue
		}
		r := inv.Run
		if r.CopyChanged || r.StdoutCut || r.OutputCutAfterExit || r.End.Code != 0 || r.End.Signal != 0 || r.End.SignalName != "" || r.End.EngineKilled || r.Markers.CouldNotStart || r.Live != nil && r.Live.CouldNotStart || r.Details.Printed == nil {
			return nil, false
		}
		a, ok := r.Details.Printed.Value.(strictjson.Array)
		if !ok {
			return nil, false
		}
		for _, v := range a {
			o := object(v)
			if o == nil {
				return nil, false
			}
			if _, ok := o["key"]; !ok {
				return nil, false
			}
			if _, ok := o["field"]; !ok {
				return nil, false
			}
		}
		return strictjson.Write(a), true
	}
	return nil, false
}
func syncExchanges(e Evidence) []observe.Exchange {
	for _, inv := range e.Captures {
		if inv.Key["family"] == "sync" && inv.Key["probe"] == "run" && inv.Run.Live != nil {
			return inv.Run.Live.Exchanges
		}
	}
	return nil
}

// SyncSearchSample derives the fixed QL52 sample solely from pristine seed and
// recorded responses. The bool reports whether seed_records could be read.
func SyncSearchSample(ch plan.Check, e Evidence) ([]SyncSample, bool) {
	seed, ok := syncSeed(ch, e)
	if !ok {
		return nil, false
	}
	p := object(ch.Preimage["parameters"])
	keys := syncExpectedKeys(ch, seed, syncExchanges(e))
	fields := map[string]string{}
	for _, r := range syncParts(seed, "/*") {
		b := syncCanonical(r)
		k := syncParts(b, "/key")
		f := syncParts(b, "/field")
		if len(k) == 1 && len(f) == 1 {
			if s, ok := f[0].(string); ok {
				fields[string(syncCanonical(k[0]))] = s
			}
		}
	}
	for _, x := range syncExpectedExchanges(ch, syncExchanges(e)) {
		for _, r := range syncParts(x.ResponseBody, syncString(object(p["records"])["part"])) {
			b := syncCanonical(r)
			k := syncParts(b, syncString(object(p["records"])["key"]))
			f := syncParts(b, syncString(object(p["search"])["field"]))
			if len(k) != 1 {
				continue
			}
			key := string(syncCanonical(k[0]))
			delete(fields, key)
			if len(f) == 1 {
				if s, ok := f[0].(string); ok {
					fields[key] = s
				}
			}
		}
	}
	type ranked struct {
		sample SyncSample
		order  [32]byte
	}
	var rows []ranked
	for k := range keys {
		v := fields[k]
		if v == "" || strings.ContainsRune(v, 0) {
			continue
		}
		rows = append(rows, ranked{SyncSample{syncDigest([]byte(k)), syncDigest(syncCanonical(v)), v}, sha256.Sum256([]byte("pql-sync-sample-1\n" + k))})
	}
	sort.Slice(rows, func(i, j int) bool { return bytes.Compare(rows[i].order[:], rows[j].order[:]) < 0 })
	var result []SyncSample
	for i, r := range rows {
		if i == 5 {
			break
		}
		result = append(result, r.sample)
	}
	return result, true
}
func syncString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// SyncSearchKey keeps the query after the store-only arguments and makes an
// option-looking value data for both binding forms.
func SyncSearchKey(ch plan.Check, value string, occurrence int, nonsense bool) plan.Object {
	s := object(object(ch.Preimage["parameters"])["search"])
	words := append(plan.Array{}, array(s["words"])...)
	words = append(words, array(s["store_only_args"])...)
	if flag, ok := object(s["query"])["flag"].(string); ok {
		words = append(words, flag+"="+value)
	} else {
		words = append(words, "--", value)
	}
	probe := "search"
	if nonsense {
		probe = "nonsense"
	}
	return plan.ProbeKey("sync", probe, words, occurrence)
}

func syncExpectedExchanges(ch plan.Check, xs []observe.Exchange) []observe.Exchange {
	p := object(ch.Preimage["parameters"])
	seq := object(p["requests"])
	last := len(array(seq["requests"]))
	marker := subject.EffectiveSyncMarker(object(ch.Subject["live"]), p)
	var result []observe.Exchange
	for _, x := range xs {
		if x.Refusal != "" || x.Class != "answered" {
			continue
		}
		result = append(result, x)
		if seq != nil && x.Position >= last && marker != nil && syncPartMatches(x.ResponseBody, marker) {
			break
		}
	}
	return result
}
func syncOutputKeys(run observe.Run, pointer string) map[string]int {
	keys := map[string]int{}
	for _, v := range syncOutputParts(run.Stdout, pointer) {
		if v != nil {
			keys[string(syncCanonical(v))]++
		}
	}
	return keys
}
func syncStoreResult(ch plan.Check, e Evidence) Result {
	if ch.Preimage["probe"] == "completeness" {
		if r := syncCompletenessMarker(ch, e); r.Level != 0 {
			return r
		}
	}
	if r := syncRecordCut(ch, e); r.Level != 0 {
		return r
	}
	p := object(ch.Preimage["parameters"])
	seed, ok := syncSeed(ch, e)
	if !ok {
		return Result{Outcome: NotObserved, Reason: "computation_failed", Level: 8}
	}
	expected := syncExpectedKeys(ch, seed, syncExchanges(e))
	red := func() Result { return Result{Outcome: "not_held", FailureKind: "predicate", Level: 8} }
	unobserved := func(cause string) Result {
		return Result{Outcome: NotObserved, Reason: "precondition_unmet", Cause: cause, Level: 8}
	}
	probe := ch.Preimage["probe"]
	if probe == "search" {
		sample, _ := SyncSearchSample(ch, e)
		if len(sample) == 0 {
			return Result{Outcome: NotObserved, Reason: "empty_target", Cause: "search_sample_empty", Level: 8}
		}
		missing := false
		truncated := false
		if len(e.Invocations) != len(sample) {
			return red()
		}
		for i, inv := range e.Invocations {
			keys := syncOutputKeys(inv.Run, syncString(object(p["search"])["key"]))
			found := false
			for k := range keys {
				found = found || syncDigest([]byte(k)) == sample[i].KeyDigest
			}
			missing = missing || !found
			truncated = truncated || !found && syncTruncated(inv.Run, object(p["search"])["truncation"])
		}
		if truncated {
			return unobserved("listing_truncated")
		}
		if missing {
			return red()
		}
	} else {
		if len(e.Invocations) != 1 {
			return red()
		}
		run := e.Invocations[0].Run
		switch probe {
		case "list", "completeness":
			keys := syncOutputKeys(run, syncString(object(p["list"])["key"]))
			whole := true
			exact := true
			for k := range expected {
				whole = whole && keys[k] > 0
			}
			for k, n := range keys {
				exact = exact && expected[k] && n == 1
			}
			truncated := syncTruncated(run, object(p["list"])["truncation"])
			if probe == "completeness" && whole && truncated {
				return red()
			}
			if truncated {
				return unobserved("listing_truncated")
			}
			if !whole || probe == "list" && !exact {
				return red()
			}
		case "nonsense":
			if len(syncOutputKeys(run, syncString(object(p["search"])["key"]))) != 0 {
				return red()
			}
		case "count":
			values := syncOutputParts(run.Stdout, syncString(object(p["count"])["pointer"]))
			if len(values) == 0 || !bytes.Equal(syncCanonical(values[0]), []byte(strconv.Itoa(len(expected)))) {
				return red()
			}
		default:
			return red()
		}
	}
	if len(expected) < 3 {
		return Result{Outcome: NotObserved, Reason: "empty_target", Cause: "record_floor", Level: 8}
	}
	return Result{Outcome: "held", Level: 8}
}

// Standard output is read under QA9, with the judge contract's bounds.
func syncOutputParts(raw []byte, pointer string) []any {
	return syncReadParts(raw, pointer, true)
}

func syncHoldsRecords(raw []byte, pointer string) bool {
	pointer = strings.TrimSuffix(pointer, "/*")
	for _, v := range syncParts(raw, pointer) {
		switch v.(type) {
		case syncObject, strictjson.Object, strictjson.Array:
			return true
		}
	}
	return false
}

func syncRecordCut(ch plan.Check, e Evidence) Result {
	p := object(ch.Preimage["parameters"])
	declaration := object(p["list"])
	if ch.Preimage["probe"] == "search" || ch.Preimage["probe"] == "nonsense" {
		declaration = object(p["search"])
	}
	needsStderr := ch.Preimage["probe"] != "count" && object(declaration["truncation"])["stream"] == "stderr"
	for _, inv := range e.Invocations {
		if inv.Key["kind"] == "enumeration" || inv.Key["computation"] != nil {
			continue
		}
		if inv.Run.StdoutCut || needsStderr && inv.Run.StderrCut {
			return Result{Outcome: NotObserved, Reason: "harness_fault", Level: 8}
		}
	}
	return Result{}
}

// QL45's marker predicate is QL42 step 22, before list exits and cut streams.
func syncCompletenessMarker(ch plan.Check, e Evidence) Result {
	p := object(ch.Preimage["parameters"])
	marker := subject.EffectiveSyncMarker(object(ch.Subject["live"]), p)
	if marker == nil {
		return Result{}
	}
	var last *observe.Exchange
	for _, x := range syncExpectedExchanges(ch, syncExchanges(e)) {
		if x.Status >= 200 && x.Status < 300 && syncHoldsRecords(x.ResponseBody, syncString(object(p["records"])["part"])) {
			copy := x
			last = &copy
		}
	}
	if last == nil || !syncPartMatches(last.ResponseBody, marker) {
		return Result{Outcome: "not_held", FailureKind: "predicate", Level: 7}
	}
	return Result{}
}
