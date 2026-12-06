package decide

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// syncRunSequence implements QL52's first three decisions, after QL42's
// general causes and before crash, budget and exit decisions.
func syncRunSequence(ch plan.Check, run observe.Run, e Evidence) Result {
	params := object(ch.Preimage["parameters"])
	sequence := object(params["requests"])
	if sequence == nil {
		return Result{}
	}
	listed := array(sequence["requests"])
	paging := object(sequence["paging"])
	marker := object(params["end_marker"])
	if marker == nil {
		for _, v := range array(object(ch.Subject["live"])["commands"]) {
			cmd := object(v)
			if strictjson.EqualJSON(cmd["words"], params["command"]) {
				marker = object(cmd["end_marker"])
				break
			}
		}
	}
	var chains [][]observe.Exchange
	for _, x := range run.Live.Exchanges {
		if x.Refusal != "" {
			continue
		}
		if len(chains) == 0 || chains[len(chains)-1][0].Position != x.Position {
			chains = append(chains, nil)
		}
		chains[len(chains)-1] = append(chains[len(chains)-1], x)
	}
	red := func() Result { return Result{Outcome: "not_held", FailureKind: "predicate", Level: 7} }
	ended := false
	var previous observe.Exchange
	for i, chain := range chains {
		if ended {
			return red()
		}
		var expected plan.Object
		if i < len(listed) {
			expected = object(listed[i])
		} else if paging != nil && len(listed) > 0 {
			expected = syncNextRequest(ch, object(listed[len(listed)-1]), paging, previous, i-len(listed)+1)
		}
		if expected == nil || !syncRequestMatches(ch, chain[0], expected) {
			return red()
		}
		last := chain[len(chain)-1]
		for j, x := range chain {
			if x.Class != "remote-failed" && x.Class != "remote-refused" {
				continue
			}
			cleared := false
			for _, next := range chain[j+1:] {
				cleared = cleared || next.Class == "answered"
			}
			if !cleared {
				cause := "remote_failed"
				if x.Class == "remote-refused" {
					cause = "remote_refused"
					if x.Cause == "derived_credential_refused" {
						cause = x.Cause
					}
				}
				return syncCovered(ch, e, x, cause)
			}
		}
		if last.Class == "answered" && last.Status >= 400 && last.Status < 500 && last.Status != 401 && last.Status != 403 {
			return syncCovered(ch, e, last, "remote_state_differs")
		}
		if paging != nil && last.Class == "answered" && last.Status >= 300 && last.Status < 400 && last.Location != "" {
			location, err := url.Parse(last.Location)
			if err == nil && location.IsAbs() && location.Scheme+"://"+location.Host != object(ch.Subject["live"])["origin"] {
				return syncCovered(ch, e, last, "bypass")
			}
		}
		previous = last
		if i+1 < len(listed) {
			continue
		}
		if last.Class != "answered" || last.Status < 200 || last.Status >= 300 {
			continue
		}
		if paging == nil {
			ended = true
			continue
		}
		if marker != nil && syncPartMatches(last.ResponseBody, marker) {
			ended = true
			continue
		}
		if limit, ok := paging["limit"].(strictjson.Number); ok {
			n, err := strconv.Atoi(string(limit))
			if err == nil && i+1 >= n {
				ended = true
				continue
			}
		}
		if paging["kind"] == "link" || paging["kind"] == "cursor" {
			_, found := syncPagingValue(last.ResponseBody, paging["part"])
			ended = !found
		}
	}
	if !ended {
		return red()
	}
	return Result{}
}

func syncCovered(ch plan.Check, e Evidence, x observe.Exchange, cause string) Result {
	reason := Reason("precondition_unmet")
	if cause == "bypass" {
		reason = "network_unverifiable"
	}
	r := Result{Outcome: NotObserved, Reason: reason, Cause: cause, Level: 7}
	if len(e.Invocations) > 0 {
		r.CauseExchange = exchangeName(e.Invocations[0].Key, x)
	}
	return r
}

func syncRequestMatches(ch plan.Check, x observe.Exchange, r plan.Object) bool {
	query := [][2]string{}
	for _, v := range array(r["query"]) {
		p := array(v)
		if len(p) != 2 {
			return false
		}
		a, aok := p[0].(string)
		b, bok := p[1].(string)
		if !aok || !bok {
			return false
		}
		query = append(query, [2]string{a, b})
	}
	// equalRequests normalizes query order and applies request volatility to both.
	body := []byte("null")
	if r["body"] != nil {
		body = strictjson.Write(r["body"])
	}
	actual := x
	if len(actual.RequestBody) == 0 {
		actual.RequestBody = []byte("null")
	}
	if len(x.RequestBody) > 0 {
		if _, ok := strictjson.Read(x.RequestBody, syncJSONBounds(), nil); !ok {
			actual.RequestBody = strictjson.Write(string(x.RequestBody))
		}
	}
	return equalRequests(actual, observe.Exchange{Method: fmt.Sprint(r["method"]), Path: fmt.Sprint(r["path"]), Query: query, RequestBody: body, Credentials: x.Credentials}, array(liveVolatile(ch)["request"]))
}

func syncNextRequest(ch plan.Check, last, paging plan.Object, previous observe.Exchange, n int) plan.Object {
	result := plan.Object{}
	for k, v := range last {
		result[k] = v
	}
	kind := paging["kind"]
	if kind == "link" {
		value, ok := syncPagingValue(previous.ResponseBody, paging["part"])
		if !ok {
			return nil
		}
		live := object(ch.Subject["live"])
		origin, ok := live["origin"].(string)
		if !ok {
			return nil
		}
		basePath, ok := live["base_path"].(string)
		if !ok {
			return nil
		}
		base, err := url.Parse(origin + strings.TrimSuffix(basePath, "/") + "/" + strings.TrimPrefix(previous.Path, "/"))
		if err != nil {
			return nil
		}
		ref, err := url.Parse(value)
		if err != nil {
			return nil
		}
		target := base.ResolveReference(ref)
		if target.Scheme+"://"+target.Host != origin || !strings.HasPrefix(target.EscapedPath(), strings.TrimSuffix(basePath, "/")+"/") {
			return nil
		}
		query, ok := syncURLQuery(target.RawQuery)
		if !ok {
			return nil
		}
		return plan.Object{"method": "GET", "path": strings.TrimPrefix(target.EscapedPath(), strings.TrimSuffix(basePath, "/")+"/"), "query": query, "body": nil}
	}
	param, ok := paging["param"].(string)
	if !ok {
		return nil
	}
	value := ""
	if kind == "cursor" {
		var found bool
		value, found = syncPagingValue(previous.ResponseBody, paging["part"])
		if !found {
			return nil
		}
	} else if kind == "counter" {
		initial := ""
		for _, v := range array(last["query"]) {
			p := array(v)
			if len(p) == 2 && p[0] == param {
				var ok bool
				initial, ok = p[1].(string)
				if !ok {
					return nil
				}
			}
		}
		counter, ok := new(big.Int).SetString(initial, 10)
		if !ok {
			return nil
		}
		step, ok := new(big.Int).SetString(fmt.Sprint(paging["step"]), 10)
		if !ok {
			return nil
		}
		counter.Add(counter, new(big.Int).Mul(step, big.NewInt(int64(n))))
		value = counter.String()
	} else {
		return nil
	}
	query := plan.Array{}
	replaced := false
	for _, v := range array(last["query"]) {
		p := array(v)
		if len(p) == 2 && p[0] == param {
			if !replaced {
				query = append(query, plan.Array{param, value})
				replaced = true
			}
		} else {
			query = append(query, v)
		}
	}
	if !replaced {
		query = append(query, plan.Array{param, value})
	}
	result["query"] = query
	return result
}

func syncURLQuery(raw string) (plan.Array, bool) {
	result := plan.Array{}
	for _, part := range strings.Split(raw, "&") {
		if part == "" {
			continue
		}
		p := strings.SplitN(part, "=", 2)
		name, err := url.QueryUnescape(p[0])
		if err != nil {
			return nil, false
		}
		value := ""
		if len(p) == 2 {
			value, err = url.QueryUnescape(p[1])
			if err != nil {
				return nil, false
			}
		}
		result = append(result, plan.Array{name, value})
	}
	return result, true
}

func syncJSONBounds() strictjson.Bounds {
	return strictjson.Bounds{Bytes: 8 << 20, Depth: 512, NumberChars: 1024, ExponentDigits: 6}
}

// Ordered objects preserve QL14 wildcard traversal order. Strict validation
// happens before token traversal, so duplicate members and extra input fail.
type syncMember struct {
	name  string
	value any
}
type syncObject []syncMember

func syncParts(raw []byte, pointer string) []any {
	if _, ok := strictjson.Read(raw, syncJSONBounds(), nil); !ok {
		return nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var read func() (any, error)
	read = func() (any, error) {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		switch v := token.(type) {
		case json.Delim:
			if v == '{' {
				o := syncObject{}
				for decoder.More() {
					key, err := decoder.Token()
					if err != nil {
						return nil, err
					}
					name, ok := key.(string)
					if !ok {
						return nil, fmt.Errorf("object member")
					}
					value, err := read()
					if err != nil {
						return nil, err
					}
					o = append(o, syncMember{name, value})
				}
				_, err = decoder.Token()
				return o, err
			}
			if v == '[' {
				a := strictjson.Array{}
				for decoder.More() {
					value, err := read()
					if err != nil {
						return nil, err
					}
					a = append(a, value)
				}
				_, err = decoder.Token()
				return a, err
			}
			return nil, fmt.Errorf("unexpected delimiter")
		case json.Number:
			return strictjson.Number(v), nil
		default:
			return token, nil
		}
	}
	root, err := read()
	if err != nil {
		return nil
	}
	values := []any{root}
	if pointer != "" {
		if !strings.HasPrefix(pointer, "/") {
			return nil
		}
		for _, part := range strings.Split(pointer[1:], "/") {
			part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
			next := []any{}
			for _, value := range values {
				switch v := value.(type) {
				case syncObject:
					for _, member := range v {
						if part == "*" || part == member.name {
							next = append(next, member.value)
						}
					}
				case strictjson.Array:
					for i, member := range v {
						if part == "*" || part == strconv.Itoa(i) {
							next = append(next, member)
						}
					}
				}
			}
			values = next
		}
	}
	var plain func(any) any
	plain = func(value any) any {
		switch v := value.(type) {
		case syncObject:
			o := strictjson.Object{}
			for _, m := range v {
				o[m.name] = plain(m.value)
			}
			return o
		case strictjson.Array:
			a := strictjson.Array{}
			for _, m := range v {
				a = append(a, plain(m))
			}
			return a
		default:
			return value
		}
	}
	for i, v := range values {
		values[i] = plain(v)
	}
	return values
}
func syncPartMatches(raw []byte, marker plan.Object) bool {
	pointer, ok := marker["pointer"].(string)
	if !ok {
		return false
	}
	for _, v := range syncParts(raw, pointer) {
		if bytes.Equal(syncCanonical(v), syncCanonical(marker["value"])) {
			return true
		}
	}
	return false
}
func syncPagingValue(raw []byte, part any) (string, bool) {
	pointer, ok := part.(string)
	if !ok {
		return "", false
	}
	values := syncParts(raw, pointer)
	if len(values) == 0 {
		return "", false
	}
	switch v := values[0].(type) {
	case string:
		return v, v != ""
	case strictjson.Number:
		return string(syncCanonical(v)), true
	}
	return "", false
}

// Canonicalize each member separately so a non-binary64 number retains its
// exact text while every other part of its containing value stays canonical.
func syncCanonical(value any) []byte {
	switch v := value.(type) {
	case strictjson.Object:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return bytes.Compare(syncUTF16(keys[i]), syncUTF16(keys[j])) < 0 })
		out := []byte{'{'}
		for i, k := range keys {
			if i > 0 {
				out = append(out, ',')
			}
			out = append(out, strictjson.AppendValue(nil, k)...)
			out = append(out, ':')
			out = append(out, syncCanonical(v[k])...)
		}
		return append(out, '}')
	case strictjson.Array:
		out := []byte{'['}
		for i, m := range v {
			if i > 0 {
				out = append(out, ',')
			}
			out = append(out, syncCanonical(m)...)
		}
		return append(out, ']')
	default:
		b, err := jcs.Canonical(value)
		if err != nil {
			return strictjson.AppendValue(nil, value)
		}
		return b
	}
}
func syncUTF16(s string) []byte {
	var out []byte
	for _, r := range s {
		if r <= 0xffff {
			out = append(out, byte(r>>8), byte(r))
		} else {
			r -= 0x10000
			hi := 0xd800 + (r >> 10)
			lo := 0xdc00 + (r & 0x3ff)
			out = append(out, byte(hi>>8), byte(hi), byte(lo>>8), byte(lo))
		}
	}
	return out
}

func syncRunResult(ch plan.Check, e Evidence) Result {
	if len(e.Invocations) != 1 {
		return Result{Fault: &plan.Fault{Rule: "QL52", Cause: "sync run lacks its invocation"}, Level: 8}
	}
	if object(ch.Preimage["parameters"])["requests"] == "not_pinned" {
		for _, v := range array(object(ch.Subject["live"])["commands"]) {
			command := object(v)
			if !strictjson.EqualJSON(command["words"], object(ch.Preimage["parameters"])["command"]) {
				continue
			}
			minimum, ok := object(command["calls"])["min"].(strictjson.Number)
			if !ok {
				break
			}
			n, err := strconv.Atoi(string(minimum))
			if err != nil {
				break
			}
			count := 0
			for _, x := range e.Invocations[0].Run.Live.Exchanges {
				if x.Refusal != "" {
					continue
				}
				if x.Class != "answered" {
					return Result{Outcome: "held", Level: 8}
				}
				count++
			}
			if count < n {
				return Result{Outcome: NotObserved, Reason: "network_unverifiable", Cause: "bypass", Level: 8}
			}
		}
	}
	return Result{Outcome: "held", Level: 8}
}
