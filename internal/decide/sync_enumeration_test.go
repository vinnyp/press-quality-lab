package decide

import (
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestSyncEnumeration(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		for _, row := range []struct {
			name, before, after, store string
			max                        string
			want                       Outcome
			cause                      string
		}{
			{"complete", `{"records":[{"id":"a"},{"id":"b"},{"id":"c"}],"end":true}`, `{"records":[{"id":"a"},{"id":"b"},{"id":"c"}],"end":true}`, `{"records":[{"id":"a"},{"id":"b"},{"id":"c"}]}`, "1", "held", ""},
			{"invalid_store_json_number", `{"records":[{"id":"a"},{"id":"b"},{"id":"c"}],"end":true}`, `{"records":[{"id":"a"},{"id":"b"},{"id":"c"}],"end":true}`, `{"records":[{"id":"a"},{"id":"b"},{"id":"c"}],"extra":111111111111111111111111111111111}`, "1", "not_held", ""},
			{"drift_ignored", `{"records":[{"id":"a"},{"id":"b"},{"id":"c"}],"end":true}`, `{"records":[{"id":"a"},{"id":"b"},{"id":"c"},{"id":"d"}],"end":true}`, `{"records":[{"id":"a"},{"id":"b"},{"id":"c"}]}`, "1", "held", ""},
			{"drift_removed", `{"records":[{"id":"a"},{"id":"b"},{"id":"c"},{"id":"d"}],"end":true}`, `{"records":[{"id":"a"},{"id":"b"},{"id":"c"}],"end":true}`, `{"records":[{"id":"a"},{"id":"b"},{"id":"c"}]}`, "1", "held", ""},
			{"missing_in_both", `{"records":[{"id":"a"},{"id":"b"},{"id":"c"}],"end":true}`, `{"records":[{"id":"a"},{"id":"b"},{"id":"c"}],"end":true}`, `{"records":[{"id":"a"},{"id":"b"}]}`, "1", "not_held", ""},
			{"truncated", `{"records":[{"id":"a"}],"next":"/api/widgets?page=2"}`, `{"records":[{"id":"a"}],"end":true}`, `{"records":[{"id":"a"}]}`, "1", NotObserved, "listing_truncated"},
			{"floor", `{"records":[{"id":"a"}],"end":true}`, `{"records":[{"id":"a"}],"end":true}`, `{"records":[{"id":"a"}]}`, "1", NotObserved, "record_floor"},
			{"red_before_floor", `{"records":[{"id":"a"}],"end":true}`, `{"records":[{"id":"a"}],"end":true}`, `{"records":[]}`, "1", "not_held", ""},
			{"last_state_active", `{"records":[{"id":"a","deleted":true},{"id":"a"},{"id":"b"},{"id":"c"}],"end":true}`, `{"records":[{"id":"a"},{"id":"b"},{"id":"c"}],"end":true}`, `{"records":[{"id":"b"},{"id":"c"}]}`, "1", "not_held", ""},
			{"last_state_deleted", `{"records":[{"id":"a"},{"id":"a","deleted":true},{"id":"b"},{"id":"c"},{"id":"d"}],"end":true}`, `{"records":[{"id":"a"},{"id":"b"},{"id":"c"},{"id":"d"}],"end":true}`, `{"records":[{"id":"b"},{"id":"c"},{"id":"d"}]}`, "1", "held", ""},
		} {
			t.Run(string(mode)+"_"+row.name, func(t *testing.T) {
				ch, e := syncRunFixture(mode)
				ch.Preimage["probe"] = "enumeration"
				params := object(ch.Preimage["parameters"])
				params["records"] = plan.Object{"part": "/records/*", "key": "/id"}
				params["treatment"] = plan.Object{"deleted": "/deleted", "value": true}
				params["list"] = plan.Object{"words": plan.Array{"list"}, "key": "/records/*/id", "truncation": nil}
				params["enumeration"] = plan.Object{"request": plan.Object{"method": "GET", "path": "widgets", "query": plan.Array{}, "body": nil}, "paging": plan.Object{"link": "/next"}, "end_marker": plan.Object{"pointer": "/end", "value": true}, "max_pages": strictjson.Number(row.max)}
				e.Captures = e.Invocations
				e.Invocations = nil
				for i, body := range []string{row.before, row.after, row.store} {
					key := plan.EnumerationKey("before", 1)
					if i == 1 {
						key = plan.EnumerationKey("after", 1)
					}
					if i == 2 {
						key = plan.ProbeKey("sync", "list", plan.Array{"list"}, 1)
					}
					run := observe.Run{Stdout: []byte(body), StdoutSeen: int64(len(body)), Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}}}
					if i < 2 {
						run.Live.Exchanges = []observe.Exchange{{Class: "answered", Status: 200, Position: 1, Ordinal: 1, Method: "GET", Path: "widgets", ResponseBody: []byte(body)}}
					}
					e.Invocations = append(e.Invocations, observe.Invocation{Key: observe.Key(key), Run: run})
				}
				got := Resolve(ch, observe.Controls{}, e)
				if got.Fault != nil || got.Outcome != row.want || got.Cause != row.cause {
					t.Fatalf("%+v", got)
				}
			})
		}
	}
}

func TestSyncBodyDepth(t *testing.T) {
	body := strings.Repeat("[", 100) + `{"id":"a"}` + strings.Repeat("]", 100)
	pointer := strings.Repeat("/0", 100) + "/id"
	if got := syncParts([]byte(body), pointer); len(got) != 1 || got[0] != "a" {
		t.Fatalf("valid body names no key: %v", got)
	}
}

func TestSyncExpectedKeys(t *testing.T) {
	for _, row := range []struct {
		name      string
		treatment any
		seed      string
		bodies    []string
		classes   []string
		want      string
	}{
		{"seed_plus_answered", "add_update", `[{"key":"seed","field":"value"}]`, []string{`{"records":[{"id":"a"}]}`, `{"records":[{"id":"b"}]}`}, []string{"answered", "remote-failed"}, `["a","seed"]`},
		{"remove_absent", "remove_absent", `[{"key":"seed","field":"value"}]`, []string{`{"records":[{"id":"a"}]}`}, []string{"answered"}, `["a"]`},
		{"deleted_per_record", plan.Object{"deleted": "/deleted", "value": true}, `[{"key":"a","field":"value"}]`, []string{`{"records":[{"id":"a","deleted":true},{"id":"b"}]}`}, []string{"answered"}, `["b"]`},
		{"marked_page_ends", "add_update", `[]`, []string{`{"records":[{"id":"a"}],"end":true}`, `{"records":[{"id":"b"}]}`}, []string{"answered", "answered"}, `["a"]`},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch, _ := syncRunFixture(plan.LiveMode)
			params := object(ch.Preimage["parameters"])
			params["records"] = plan.Object{"part": "/records/*", "key": "/id"}
			params["treatment"] = row.treatment
			params["end_marker"] = plan.Object{"pointer": "/end", "value": true}
			var exchanges []observe.Exchange
			for i, body := range row.bodies {
				exchanges = append(exchanges, observe.Exchange{Position: i + 1, Ordinal: 1, Class: row.classes[i], Status: 200, ResponseBody: []byte(body)})
			}
			keys := syncExpectedKeys(ch, []byte(row.seed), exchanges)
			actual := []string{}
			for key, present := range keys {
				if present {
					actual = append(actual, key)
				}
			}
			sort.Strings(actual)
			encoded := "[" + strings.Join(actual, ",") + "]"
			if encoded != row.want {
				t.Fatalf("keys %s", encoded)
			}
		})
	}
}

func TestSyncEnumerationEdges(t *testing.T) {
	for _, row := range []struct {
		name, body     string
		status, page   int
		paging         any
		marker         any
		next, complete bool
	}{
		{"max_with_link", `{"next":"/api/widgets?page=2"}`, 200, 2, plan.Object{"link": "/next"}, nil, false, false},
		{"missing_link_at_max", `{"records":[]}`, 200, 2, plan.Object{"link": "/next"}, nil, false, true},
		{"marker_at_max", `{"end":true,"next":"/api/widgets"}`, 200, 2, plan.Object{"link": "/next"}, plan.Object{"pointer": "/end", "value": true}, false, true},
		{"continue_relative", `{"next":"?page=2"}`, 200, 1, plan.Object{"link": "/next"}, nil, true, false},
		{"off_origin", `{"next":"https://other.invalid/api/widgets"}`, 200, 1, plan.Object{"link": "/next"}, nil, false, false},
		{"outside_base", `{"next":"/outside"}`, 200, 1, plan.Object{"link": "/next"}, nil, false, false},
		{"redirect", `{"end":true}`, 302, 1, plan.Object{"link": "/next"}, plan.Object{"pointer": "/end", "value": true}, false, false},
		{"unpaged_marker_absent", `{}`, 200, 1, "unpaged", plan.Object{"pointer": "/end", "value": true}, false, false},
		{"unpaged", `{}`, 200, 1, "unpaged", nil, false, true},
		{"wildcard_first", `{"links":["/api/widgets?page=2","https://other.invalid/api/widgets"]}`, 200, 1, plan.Object{"link": "/links/*"}, nil, true, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch, _ := syncRunFixture(plan.LiveMode)
			object(ch.Preimage["parameters"])["enumeration"] = plan.Object{"paging": row.paging, "end_marker": row.marker, "max_pages": strictjson.Number("2")}
			run := observe.Run{Live: &observe.LiveFacts{Exchanges: []observe.Exchange{{Class: "answered", Status: row.status, Path: "widgets", ResponseBody: []byte(row.body)}}}}
			next, complete := SyncEnumerationNext(ch, row.page, run)
			if (next != nil) != row.next || complete != row.complete {
				t.Fatalf("next %v completed %v", next, complete)
			}
			if next != nil && next["path"] != "widgets" {
				t.Fatalf("relative request %v", next)
			}
		})
	}
}

func TestSyncLinkClientsAgree(t *testing.T) {
	for _, row := range []struct {
		name, link string
		want       plan.Object
	}{
		{"empty", "", plan.Object{"method": "GET", "path": "items", "query": plan.Array{plan.Array{"page", "2"}}, "body": nil}},
		{"fragment", "#part", plan.Object{"method": "GET", "path": "items", "query": plan.Array{plan.Array{"page", "2"}}, "body": nil}},
		{"query", "?page=3", plan.Object{"method": "GET", "path": "items", "query": plan.Array{plan.Array{"page", "3"}}, "body": nil}},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch, _ := syncRunFixture(plan.LiveMode)
			x := observe.Exchange{Path: "/items", Query: [][2]string{{"page", "2"}}, ResponseBody: strictjson.Write(plan.Object{"next": row.link})}
			enumeration := syncLinkRequest(ch, x, row.link)
			if !strictjson.EqualJSON(enumeration, row.want) {
				t.Fatalf("enumeration %v want %v", enumeration, row.want)
			}
			// An empty part is no successor under QL46; the resolver itself
			// still retains the base query for an empty reference.
			if row.link == "" {
				return
			}
			next := syncNextRequest(ch, plan.Object{}, plan.Object{"kind": "link", "part": "/next"}, x, 1)
			if !strictjson.EqualJSON(next, row.want) {
				t.Fatalf("sync %v want %v", next, row.want)
			}
		})
	}
}

func TestSyncEnumerationSyncEnded(t *testing.T) {
	ch, e := syncRunFixture(plan.LiveMode)
	ch.Preimage["probe"] = "enumeration"
	e.Captures = e.Invocations
	e.Invocations = nil
	e.Captures[0].Run.End.Code = 1
	got := Resolve(ch, observe.Controls{}, e)
	if got.Outcome != NotObserved || got.Reason != "precondition_unmet" || got.Cause != "sync_ended" {
		t.Fatalf("%+v", got)
	}
}

func TestSyncEnumerationStoreAlone(t *testing.T) {
	ch, e := syncRunFixture(plan.LiveMode)
	ch.Preimage["probe"] = "enumeration"
	e.Captures = e.Invocations
	e.Invocations = []observe.Invocation{{Key: observe.Key(plan.ProbeKey("sync", "list", plan.Array{"list"}, 1)), Run: observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, Exchanges: []observe.Exchange{{Class: "remote-failed", Position: 1, Ordinal: 1, Status: 503}}}}}}
	got := Resolve(ch, observe.Controls{}, e)
	if got.Outcome != NotObserved || got.Reason != "precondition_unmet" || got.Cause != "store_not_read_alone" {
		t.Fatalf("%+v", got)
	}
}
