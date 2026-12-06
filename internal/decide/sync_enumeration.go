package decide

import (
	"bytes"
	"net/url"
	"strconv"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// SyncEnumerationNext derives the next engine request from the observed page.
// A nil request with complete false means the listing ended uncompleted.
func SyncEnumerationNext(ch plan.Check, page int, run observe.Run) (plan.Object, bool) {
	d := object(object(ch.Preimage["parameters"])["enumeration"])
	if run.Live == nil || len(run.Live.Exchanges) != 1 {
		return nil, false
	}
	x := run.Live.Exchanges[0]
	if x.Class != "answered" || x.Status < 200 || x.Status >= 300 {
		return nil, false
	}
	if marker := object(d["end_marker"]); marker != nil && syncPartMatches(x.ResponseBody, marker) {
		return nil, true
	}
	if d["paging"] == "unpaged" {
		return nil, d["end_marker"] == nil
	}
	link, ok := syncPagingValue(x.ResponseBody, object(d["paging"])["link"])
	if !ok {
		return nil, true
	}
	maximum, err := strconv.Atoi(stringNumber(d["max_pages"]))
	if err != nil || page >= maximum {
		return nil, false
	}
	return syncLinkRequest(ch, x, link), false
}

// syncLinkTarget resolves against the upstream request URL, retaining its query.
func syncLinkTarget(ch plan.Check, x observe.Exchange, link string) *url.URL {
	live := object(ch.Subject["live"])
	origin, ok := live["origin"].(string)
	if !ok {
		return nil
	}
	basePath, ok := live["base_path"].(string)
	if !ok {
		return nil
	}
	base, err := url.Parse(origin + strings.TrimSuffix(basePath, "/") + "/" + strings.TrimPrefix(x.Path, "/"))
	if err != nil {
		return nil
	}
	q := url.Values{}
	for _, p := range x.Query {
		q.Add(p[0], p[1])
	}
	base.RawQuery = q.Encode()
	ref, err := url.Parse(link)
	if err != nil {
		return nil
	}
	target := base.ResolveReference(ref)
	return target
}

// syncAllowedLink applies QL31 to the unresolved path, before ResolveReference
// can erase dot segments. Both enumeration and pinned links use this check.
func syncAllowedLink(ch plan.Check, x observe.Exchange, link string) *url.URL {
	ref, err := url.Parse(link)
	if err != nil {
		return nil
	}
	rawPath := ref.EscapedPath()
	lower := strings.ToLower(rawPath + " " + ref.Path)
	if ref.User != nil || strings.Contains(ref.Path, `\`) || strings.Contains(lower, "%2e") || strings.Contains(lower, "%2f") || strings.Contains(lower, "%5c") {
		return nil
	}
	for _, segment := range strings.Split(rawPath, "/") {
		if segment == "." || segment == ".." {
			return nil
		}
	}
	target := syncLinkTarget(ch, x, link)
	if target == nil {
		return nil
	}
	live := object(ch.Subject["live"])
	basePath, ok := live["base_path"].(string)
	if !ok {
		return nil
	}
	root := strings.TrimSuffix(basePath, "/")
	path := target.EscapedPath()
	if target.Scheme+"://"+target.Host != live["origin"] || (path != root && !strings.HasPrefix(path, root+"/")) {
		return nil
	}
	return target
}

func syncLinkOutside(ch plan.Check, x observe.Exchange, link string) bool {
	return syncAllowedLink(ch, x, link) == nil
}

func syncLinkRequest(ch plan.Check, x observe.Exchange, link string) plan.Object {
	target := syncAllowedLink(ch, x, link)
	if target == nil {
		return nil
	}
	live := object(ch.Subject["live"])
	basePath, ok := live["base_path"].(string)
	if !ok {
		return nil
	}
	root := strings.TrimSuffix(basePath, "/")
	path := strings.TrimPrefix(strings.TrimPrefix(target.EscapedPath(), root), "/")
	query, ok := syncURLQuery(target.RawQuery)
	if !ok {
		return nil
	}
	return plan.Object{"method": "GET", "path": path, "query": query, "body": nil}
}

func stringNumber(v any) string { return string(syncCanonical(v)) }

func syncRecordKeys(raw []byte, records, treatment plan.Object) map[string]bool {
	keys := map[string]bool{}
	part, ok := records["part"].(string)
	if !ok {
		return keys
	}
	pointer, ok := records["key"].(string)
	if !ok {
		return keys
	}
	for _, record := range syncParts(raw, part) {
		body := syncCanonical(record)
		values := syncParts(body, pointer)
		if len(values) != 1 {
			continue
		}
		if !syncKeyType(values[0]) {
			continue
		}
		deleted := false
		if treatment != nil {
			p, ok := treatment["deleted"].(string)
			if ok {
				deleted = syncPartMatches(body, plan.Object{"pointer": p, "value": treatment["value"]})
			}
		}
		keys[string(syncCanonical(values[0]))] = !deleted
	}
	return keys
}

func syncEnumerationResult(ch plan.Check, e Evidence) Result {
	if r := syncRecordCut(ch, e); r.Level != 0 {
		return r
	}
	params := object(ch.Preimage["parameters"])
	before, after := map[string]bool{}, map[string]bool{}
	completed := map[string]bool{}
	var store observe.Run
	for _, inv := range e.Invocations {
		if inv.Key["kind"] != "enumeration" {
			store = inv.Run
			continue
		}
		when, ok := inv.Key["when"].(string)
		if !ok {
			continue
		}
		n, err := strconv.Atoi(stringNumber(inv.Key["page"]))
		if err != nil {
			continue
		}
		_, done := SyncEnumerationNext(ch, n, inv.Run)
		completed[when] = done
		if inv.Run.Live == nil {
			continue
		}
		for _, x := range inv.Run.Live.Exchanges {
			if x.Class != "answered" || x.Status < 200 || x.Status >= 300 {
				continue
			}
			target := before
			if when == "after" {
				target = after
			}
			for k, present := range syncRecordKeys(x.ResponseBody, object(params["records"]), object(params["treatment"])) {
				target[k] = present
			}
		}
	}
	if !completed["before"] || !completed["after"] || syncTruncated(store, object(params["list"])["truncation"]) {
		return Result{Outcome: NotObserved, Reason: "precondition_unmet", Cause: "listing_truncated", Level: 8}
	}
	pointer, ok := object(params["list"])["key"].(string)
	if !ok {
		return Result{Outcome: "not_held", FailureKind: "predicate", Level: 8}
	}
	keys := map[string]bool{}
	for _, key := range syncOutputParts(store.Stdout, pointer) {
		if key != nil {
			keys[string(syncCanonical(key))] = true
		}
	}
	count := 0
	for key, present := range before {
		if !present || !after[key] {
			continue
		}
		count++
		if !keys[key] {
			return Result{Outcome: "not_held", FailureKind: "predicate", Level: 8}
		}
	}
	if count < 3 {
		return Result{Outcome: NotObserved, Reason: "empty_target", Cause: "record_floor", Level: 8}
	}
	return Result{Outcome: "held", Level: 8}
}

func syncTruncated(run observe.Run, v any) bool {
	d := object(v)
	if d == nil {
		return false
	}
	if text, ok := d["contains"].(string); ok {
		stream := run.Stdout
		if d["stream"] == "stderr" {
			stream = run.Stderr
		}
		return bytes.Contains(stream, []byte(text))
	}
	pointer, ok := d["pointer"].(string)
	if !ok {
		return false
	}
	for _, v := range syncOutputParts(run.Stdout, pointer) {
		if bytes.Equal(syncCanonical(v), syncCanonical(d["value"])) {
			return true
		}
	}
	return false
}

func syncExpectedKeys(ch plan.Check, seed []byte, xs []observe.Exchange) map[string]bool {
	params := object(ch.Preimage["parameters"])
	keys := map[string]bool{}
	if params["treatment"] != "remove_absent" {
		for _, record := range syncParts(seed, "/*") {
			values := syncParts(syncCanonical(record), "/key")
			if len(values) == 1 {
				switch values[0].(type) {
				case string, syncRawString, strictjson.Number:
					keys[string(syncCanonical(values[0]))] = true
				}
			}
		}
	}
	for _, x := range syncExpectedExchanges(ch, xs) {
		for key, present := range syncRecordKeys(x.ResponseBody, object(params["records"]), object(params["treatment"])) {
			if present {
				keys[key] = true
			} else {
				delete(keys, key)
			}
		}
	}
	return keys
}

func syncEnumerationPrecondition(ch plan.Check, e Evidence) Result {
	for _, inv := range e.Captures {
		if inv.Key["family"] != "sync" || inv.Key["probe"] != "run" {
			continue
		}
		own := ch
		own.Preimage = plan.Object{}
		for k, v := range ch.Preimage {
			own.Preimage[k] = v
		}
		own.Preimage["probe"] = "run"
		own = CommonCheck(own)
		run := inv.Run
		if run.Live == nil || run.CopyChanged || run.End.EngineKilled || run.End.Signal != 0 || run.End.SignalName != "" || run.Live.CouldNotStart || !acceptedCode(own, run.End.Code) || run.Live.Timing.OverBudget || run.Live.Timing.AtCeiling {
			return Result{Outcome: NotObserved, Reason: "precondition_unmet", Cause: "sync_ended", Level: 7}
		}
		ownEvidence := e
		ownEvidence.Invocations = []observe.Invocation{inv}
		return syncSequence(own, run, ownEvidence, true)
	}
	return Result{Outcome: NotObserved, Reason: "precondition_unmet", Cause: "sync_ended", Level: 7}
}

func syncKeyType(v any) bool {
	switch v.(type) {
	case string, syncRawString, strictjson.Number:
		return true
	}
	return false
}
