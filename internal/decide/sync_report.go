package decide

import (
	"sort"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

// SyncReport contains only digest names for record keys and sampled values.
// It describes the evidence, including records the declaration cannot read.
func SyncReport(ch plan.Check, e Evidence) plan.Object {
	if ch.Preimage["probe"] == "run" {
		pages := 0
		for _, inv := range e.Invocations {
			if inv.Run.Live != nil {
				pages += syncPageCount(ch, inv.Run.Live.Exchanges)
			}
		}
		return plan.Object{"pages": pages}
	}
	if ch.Preimage["probe"] == "enumeration" {
		p := object(ch.Preimage["parameters"])
		before, after := map[string]bool{}, map[string]bool{}
		skipped := plan.Array{}
		for _, inv := range e.Invocations {
			if inv.Key["kind"] != "enumeration" || inv.Run.Live == nil {
				continue
			}
			target := before
			if inv.Key["when"] == "after" {
				target = after
			}
			for _, x := range inv.Run.Live.Exchanges {
				if x.Class != "answered" || x.Status < 200 || x.Status >= 300 {
					continue
				}
				skipped = append(skipped, syncSkipped(x.ResponseBody, syncString(object(p["records"])["part"]), syncString(object(p["records"])["key"]), "", false)...)
				for k, present := range syncRecordKeys(x.ResponseBody, object(p["records"]), object(p["treatment"])) {
					target[k] = present
				}
			}
		}
		return plan.Object{"before_keys": syncKeyDigests(before), "after_keys": syncKeyDigests(after), "skipped": skipped}
	}

	seed, ok := syncSeed(ch, e)
	report := plan.Object{"seed_computed": ok, "expected_keys": plan.Array{}, "sample": plan.Array{}, "skipped": plan.Array{}}
	if !ok {
		return report
	}
	keys := syncExpectedKeys(ch, seed, syncExchanges(e))
	report["expected_keys"] = syncKeyDigests(keys)
	sample, _ := SyncSearchSample(ch, e)
	for _, row := range sample {
		report["sample"] = append(array(report["sample"]), plan.Object{"key_sha256": row.KeyDigest, "value_sha256": row.ValueDigest})
	}
	skipped := plan.Array{}
	p := object(ch.Preimage["parameters"])
	read := func(raw []byte, part, key, field string) {
		skipped = append(skipped, syncSkipped(raw, part, key, field, object(p["search"]) != nil)...)
	}

	read(seed, "/*", "/key", "/field")
	for _, x := range syncExpectedExchanges(ch, syncExchanges(e)) {
		read(x.ResponseBody, syncString(object(p["records"])["part"]), syncString(object(p["records"])["key"]), syncString(object(p["search"])["field"]))
	}
	report["skipped"] = skipped
	report["pages"] = syncPageCount(ch, syncExchanges(e))
	return report
}

// SyncReportKey keeps sampled search arguments out of report metadata. The
// invocation's original key remains in memory for execution and matching.
func SyncReportKey(key observe.Key) observe.Key {
	if key["family"] != "sync" || key["probe"] != "search" {
		return key
	}
	result := observe.Key{}
	for k, v := range key {
		result[k] = v
	}
	words := append(plan.Array{}, array(key["words"])...)
	if len(words) > 0 {
		last := syncString(words[len(words)-1])
		prefix, value := "", last
		if strings.HasPrefix(last, "--") && (len(words) < 2 || words[len(words)-2] != "--") {
			if i := strings.IndexByte(last, '='); i >= 0 {
				prefix, value = last[:i+1], last[i+1:]
			}
		}
		words[len(words)-1] = prefix + "sha256:" + syncDigest(syncCanonical(value))
	}
	result["words"] = words
	return result
}

func syncKeyDigests(keys map[string]bool) plan.Array {
	names := []string{}
	for k, present := range keys {
		if present {
			names = append(names, syncDigest([]byte(k)))
		}
	}
	sort.Strings(names)
	result := plan.Array{}
	for _, name := range names {
		result = append(result, name)
	}
	return result
}

func syncSkipped(raw []byte, part, key, field string, search bool) plan.Array {
	skipped := plan.Array{}

	for _, record := range syncParts(raw, part) {
		b := syncCanonical(record)
		ks := syncParts(b, key)
		reason := ""
		if len(ks) != 1 {
			reason = "key_cardinality"
		} else if !syncKeyType(ks[0]) {
			reason = "key_type"
		}
		if reason != "" {
			skipped = append(skipped, plan.Object{"record_sha256": syncDigest(b), "reason": reason})
			continue
		}
		if !search {
			continue
		}
		fs := syncParts(b, field)
		if len(fs) != 1 {
			reason = "field_cardinality"
		} else if _, raw := fs[0].(syncRawString); raw {
			reason = "field_lone_surrogate"
		} else if v, ok := fs[0].(string); !ok || v == "" {
			reason = "field_not_nonempty_string"
		} else if strings.ContainsRune(v, 0) {
			reason = "field_nul"
		}
		if reason != "" {
			entry := plan.Object{"key_sha256": syncDigest(syncCanonical(ks[0])), "reason": reason}
			if len(fs) == 1 {
				entry["value_sha256"] = syncDigest(syncCanonical(fs[0]))
			}
			skipped = append(skipped, entry)
		}
	}
	return skipped
}

func syncPageCount(ch plan.Check, xs []observe.Exchange) int {
	part := syncString(object(object(ch.Preimage["parameters"])["records"])["part"])
	positions := map[int]bool{}
	for _, x := range syncExpectedExchanges(ch, xs) {
		if x.Status >= 200 && x.Status < 300 && syncHoldsRecords(x.ResponseBody, part) {
			positions[x.Position] = true
		}
	}
	return len(positions)
}
