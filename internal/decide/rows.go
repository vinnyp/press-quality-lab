package decide

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

// RowStatus distinguishes a count from output that could not be counted.
type RowStatus string

// CountRows reads drained output under QP22, before any output replacements.
func CountRows(raw []byte, cut bool, location subject.RowLocation) (int64, RowStatus) {
	if cut {
		return 0, "cut"
	}
	read := func(raw []byte) (any, bool) {
		return strictjson.Read(raw, strictjson.Bounds{Bytes: 1 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
	}
	if location.Format == "json" {
		v, ok := read(raw)
		if !ok {
			return 0, "unreadable"
		}
		v, ok = jsonPointer(v, location.Pointer)
		if !ok {
			return 0, "unreadable"
		}
		if v == nil {
			return 0, ""
		}
		if location.SingleRecord {
			if record, ok := v.(strictjson.Object); ok {
				if len(record) == 0 {
					return 0, ""
				}
				return 1, ""
			}
			return 0, "unreadable"
		}
		if a, ok := v.(strictjson.Array); ok {
			return int64(len(a)), ""
		}
		return 0, "unreadable"
	}
	var n int64
	for line := range bytes.SplitSeq(raw, []byte{'\n'}) {
		if len(bytes.Trim(line, " \t\r\n")) == 0 {
			continue
		}
		v, ok := read(line)
		if !ok {
			return 0, "unreadable"
		}
		v, ok = jsonPointer(v, location.Pointer)
		if !ok || v == nil {
			continue
		}
		if a, ok := v.(strictjson.Array); ok && len(a) == 0 {
			continue
		}
		n++
	}
	return n, ""
}

// CountToolRows selects the declared source from the unmodified call result.
func CountToolRows(raw []byte, cut bool, location subject.RowLocation) (int64, RowStatus) {
	if cut {
		return 0, "cut"
	}
	v, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: 1 << 20, Depth: 512, NumberChars: 1 << 20, ExponentDigits: 1 << 20}, nil)
	if !ok {
		return 0, "unreadable"
	}
	result := object(v)
	if location.Source == "structured" {
		content, present := result["structuredContent"]
		if !present {
			return 0, "unreadable"
		}
		return CountRows(strictjson.Write(content), false, location)
	}
	var items [][]byte
	for _, v := range array(result["content"]) {
		item := object(v)
		if item["type"] == "text" {
			if text, ok := item["text"].(string); ok {
				items = append(items, []byte(text))
			}
		}
	}
	if location.Item != nil {
		if *location.Item >= len(items) {
			return 0, "unreadable"
		}
		return CountRows(items[*location.Item], false, location)
	}
	var separator []byte
	if location.Format == "ndjson" {
		separator = []byte{'\n'}
	}
	return CountRows(bytes.Join(items, separator), false, location)
}

// RowCounts retains each counted run for the stored report.
type RowCounts struct {
	CheckID string
	Runs    []RunRowCount
}
type RunRowCount struct {
	Run    int
	Count  int64
	Status RowStatus
}

func countCheckRows(ch plan.Check, e Evidence) *RowCounts {
	if ch.Rows == nil {
		return nil
	}
	counts := &RowCounts{CheckID: ch.ID}
	for _, inv := range e.Invocations {
		if inv.Key["computation"] != nil || inv.Key["kind"] == "server_start" {
			continue
		}
		var n int64
		var status RowStatus
		if inv.Run.Live != nil && inv.Run.Live.MCP != nil {
			n, status = CountToolRows(inv.Run.Live.MCP.Result, inv.Run.Live.MCP.Cut, ch.Rows.Location)
		} else {
			n, status = CountRows(inv.Run.Stdout, inv.Run.StdoutCut, ch.Rows.Location)
		}
		counts.Runs = append(counts.Runs, RunRowCount{Run: len(counts.Runs) + 1, Count: n, Status: status})
	}
	return counts
}

func rowsResult(ch plan.Check, e Evidence, r Result) Result {
	r.Rows = countCheckRows(ch, e)
	if r.Rows == nil || r.Outcome != "held" {
		return r
	}
	// Each cause is considered over all runs before trying the next cause.
	for _, cause := range []string{"rows_cut", "rows_unreadable", "zero_rows"} {
		for _, run := range r.Rows.Runs {
			applies := cause == "rows_cut" && run.Status == "cut" || cause == "rows_unreadable" && run.Status == "unreadable" || cause == "zero_rows" && run.Status == "" && run.Count == 0 && !ch.Rows.MayBeEmpty
			if applies {
				r.Outcome = NotObserved
				r.Cause = cause
				switch cause {
				case "rows_cut":
					r.Reason = "harness_fault"
				case "rows_unreadable":
					r.Reason = "precondition_unmet"
				case "zero_rows":
					r.Reason = "empty_target"
				}
				r.TargetSize = nil
				return r
			}
		}
	}
	return r
}

func emptyRowsComparison(ch plan.Check, e Evidence) bool {
	if ch.Rows == nil || !ch.Rows.MayBeEmpty {
		return false
	}
	counts := countCheckRows(ch, e)
	if len(counts.Runs) != 2 {
		return false
	}
	for _, run := range counts.Runs {
		if run.Status != "" || run.Count != 0 {
			return false
		}
	}
	return true
}
