package decide

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// invocationCause supplies only the exchange identities QL40 permits. Detail
// such as a record-key digest is not an exchange and stays off this field.
func invocationCause(ch plan.Check, inv observe.Invocation, r Result) Result {
	if r.Cause == "" {
		return r
	}
	var chosen *observe.Exchange
	if inv.Run.Live == nil {
		return r
	}
	xs := orderedLiveExchanges(inv.Run.Live.Exchanges)
	if r.Cause == "calls_exceeded" {
		maximum, ok := declaredMaximum(ch)
		if ok {
			count := 0
			for _, x := range xs {
				if isCall(x) {
					count++
					if count > maximum {
						r.CauseExchange = exchangeName(inv.Key, x)
						return r
					}
				}
			}
		}
		return r
	}
	// A request assertion has already selected its covered exchange. Keep
	// that selection while supplying the actual reading invocation's key.
	if r.CauseExchange != "" && (r.Cause == "remote_state_differs" || r.Cause == "remote_failed" || r.Cause == "remote_refused" || r.Cause == "derived_credential_refused" || r.Cause == "bypass") {
		v, ok := strictjson.Read([]byte(r.CauseExchange), strictjson.Bounds{Bytes: 16384, Depth: 100, NumberChars: 1024, ExponentDigits: 6}, nil)
		if ok {
			name := object(v)
			for _, x := range xs {
				if fmt.Sprint(name["position"]) == strconv.Itoa(x.Position) && fmt.Sprint(name["ordinal"]) == strconv.Itoa(x.Ordinal) && name["method"] == x.Method {
					r.CauseExchange = exchangeName(inv.Key, x)
					return r
				}
			}
		}
	}
	lastAnswered := map[int]int{}
	for i, x := range xs {
		if x.Class == "answered" {
			lastAnswered[x.Position] = i + 1
		}
	}
	for i := range xs {
		x := &xs[i]
		match := false
		switch r.Cause {
		case "foreign_credential":
			match = x.Class == "foreign"
		case "exchange_bound":
			match = x.Closed == "bound" || x.Cause == "exchange_bound"
		case "not_recorded":
			match = x.Class == "unmatched"
		case "store_not_read_alone":
			match = x.Refusal == ""
		case "remote_failed", "remote_refused", "derived_credential_refused":
			cause := "remote_failed"
			if x.Class == "remote-refused" {
				cause = "remote_refused"
				if x.Cause == "derived_credential_refused" {
					cause = x.Cause
				}
			}
			match = (x.Class == "remote-failed" || x.Class == "remote-refused") && cause == r.Cause && lastAnswered[x.Position] <= i+1
		case "remote_state_differs":
			match = x.Class == "answered" && x.Status >= 400 && x.Status < 500 && x.Status != 401 && x.Status != 403
		case "bypass":
			match = redirectBypass(ch, *x)
		case "budget_diverged":
			return r // The comparing predicate names the exact request.
		default:
			r.CauseExchange = ""
			return r
		}
		if match {
			chosen = x
			break
		}
	}
	if chosen != nil {
		r.CauseExchange = exchangeName(inv.Key, *chosen)
	}
	return r
}

func redirectBypass(ch plan.Check, x observe.Exchange) bool {
	if x.OriginalLocation == "" || x.Status < 300 || x.Status >= 400 {
		return false
	}
	u := syncLinkTarget(ch, x, x.OriginalLocation)
	live := object(ch.Subject["live"])
	base, ok := live["base_path"].(string)
	return u != nil && ok && sameLiveOrigin(ch, u) && u.Path != base && !strings.HasPrefix(u.Path, strings.TrimSuffix(base, "/")+"/")
}

func isCall(x observe.Exchange) bool {
	return x.Refusal == "" && (x.Class == "answered" || x.Class == "remote-refused" || x.Class == "remote-failed")
}

func declaredMaximum(ch plan.Check) (int, bool) {
	if object(ch.Preimage["invocation"]) == nil {
		pre := plan.Object{}
		for k, v := range ch.Preimage {
			pre[k] = v
		}
		pre["invocation"] = plan.Object{"words": pre["words"]}
		ch.Preimage = pre
	}
	declaration := requestDeclaration(ch)
	value, present := declaration["calls"]
	if ch.Preimage["family"] == "mcp" && (ch.Preimage["probe"] == "start" || ch.Preimage["probe"] == "listing") {
		value, present = object(object(ch.Subject["live"])["mcp"])["calls_per_start"]
	}
	if present && value == nil {
		return 0, true
	}
	calls := object(value)
	n, err := strconv.Atoi(fmt.Sprint(calls["max"]))
	return n, err == nil && n >= 0
}

// sameLiveOrigin uses the relay's host comparison: host case and an explicit
// default port do not change an origin.
func sameLiveOrigin(ch plan.Check, target *url.URL) bool {
	origin, err := url.Parse(stringValue(object(ch.Subject["live"])["origin"]))
	if err != nil {
		return false
	}
	port := func(u *url.URL) string {
		if u.Port() != "" {
			return u.Port()
		}
		if u.Scheme == "https" {
			return "443"
		}
		return "80"
	}
	return target.Scheme == origin.Scheme && strings.EqualFold(target.Hostname(), origin.Hostname()) && port(target) == port(origin)
}

func offOriginRedirect(ch plan.Check, x observe.Exchange) bool {
	if x.Class != "answered" || x.Status < 300 || x.Status >= 400 || x.OriginalLocation == "" {
		return false
	}
	target := syncLinkTarget(ch, x, x.OriginalLocation)
	return target != nil && !sameLiveOrigin(ch, target)
}
