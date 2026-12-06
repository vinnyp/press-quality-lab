package decide

import (
	"reflect"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

// outputKeySignal reads only the current invocation and earlier invocations in
// its shared runbook home. Enumeration and unrelated grade evidence never count.
func outputKeySignal(ch plan.Check, run observe.Run, e Evidence) Result {
	if bypassExempt(ch) {
		return Result{}
	}
	if run.StdoutCut || run.OutputCutAfterExit {
		return Result{}
	}
	sync := object(object(ch.Subject["live"])["sync"])
	if sync == nil {
		return Result{}
	}
	own := ch
	pre := plan.Object{}
	for k, v := range ch.Preimage {
		pre[k] = v
	}
	pre["parameters"] = sync
	own.Preimage = pre
	seed, ok := syncSeed(own, e)
	if !ok {
		return Result{}
	}
	held := map[string]bool{}
	for _, v := range syncParts(seed, "/*/key") {
		held[string(syncCanonical(v))] = true
	}
	words := array(object(ch.Preimage["invocation"])["words"])
	if words == nil {
		words = array(ch.Preimage["words"])
	}
	// A step's words also hold its arguments; select the declared command
	// with the longest word prefix before consulting the sync key declarations.
	longest := -1
	command := words
	for _, v := range array(ch.Subject["commands"]) {
		prefix := array(object(v)["words"])
		if len(prefix) <= len(words) && len(prefix) > longest && reflect.DeepEqual(prefix, words[:len(prefix)]) {
			command = prefix
			longest = len(prefix)
		}
	}
	words = command
	for _, name := range []string{"list", "search"} {
		decl := object(sync[name])
		if decl == nil || !reflect.DeepEqual(array(decl["words"]), words) {
			continue
		}
		records := object(decl["response"])
		if records == nil {
			records = object(sync["records"])
		}
		xs := append([]observe.Exchange{}, run.Live.Exchanges...)
		if ch.Preimage["runbook"] != nil {
			for _, inv := range e.Captures {
				book, _ := authoredInvocationStep(ch, inv.Key)
				if inv.Key["kind"] == "server_start" {
					book = inv.Key["runbook"]
				}
				if book == ch.Preimage["runbook"] && inv.Key["computation"] == nil && inv.Run.Live != nil {
					xs = append(xs, inv.Run.Live.Exchanges...)
				}
			}
		}
		for _, x := range xs {
			if x.Class == "answered" {
				for k := range syncRecordKeys(x.ResponseBody, records, nil) {
					held[k] = true
				}
			}
		}
	}
	for _, name := range []string{"list", "search"} {
		decl := object(sync[name])
		if decl == nil || !reflect.DeepEqual(array(decl["words"]), words) {
			continue
		}
		for _, v := range syncOutputParts(run.Stdout, syncString(decl["key"])) {
			if v == nil {
				continue
			}
			key := syncCanonical(v)
			if !held[string(key)] {
				return Result{Outcome: NotObserved, Reason: "network_unverifiable", Cause: "record_key_unexplained", CauseExchange: "sha256:" + syncDigest(key), Level: 7}
			}
		}
	}
	return Result{}
}

// bypassExempt applies QL35's family exemptions to both step 15 signals.
func bypassExempt(ch plan.Check) bool {
	family := ch.Preimage["family"]
	return family == "discovery" || family == "error_path" || family == "key_leak" || family == "sync" && ch.Preimage["probe"] != "run" || family == "source_label" && ch.Preimage["probe"] == "store"
}
