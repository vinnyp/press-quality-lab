package recording

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// ReplayCredential is a replayed declaration, containing canaries only.
type ReplayCredential struct {
	Env, Query string
	Placed     livemask.Credential
}

// ReplayInvocation supplies the already-placed QL56 key and QL14 policy.
// Keys contain placeholders; PerGrade contains the actual values passed.
type ReplayInvocation struct {
	Key      strictjson.Object
	Volatile strictjson.Array
	PerGrade []string
}

type replayInvocation struct {
	policy ReplayInvocation
	rows   []strictjson.Object
	used   []bool
}

// Replayer matches grade-owned invocation ids to recording keys. It never
// contacts an upstream, judges a check, or mutates the recording set.
type Replayer struct {
	mu             sync.Mutex
	served         []*ServedInvocation
	servedByID     map[string]*ServedInvocation
	pending        map[string][]servedMatch
	set            *ReplaySet
	credentials    []ReplayCredential
	masker         *livemask.Masker
	invocations    map[string]*replayInvocation
	responsePolicy livemask.HeaderPolicy
	numberOrdinals map[int]string
	numberMasks    map[string]bool
}

func NewReplayer(set *ReplaySet, credentials []ReplayCredential, policy ...livemask.HeaderPolicy) (*Replayer, error) {
	if set == nil || set.Unusable != "" {
		return nil, errors.New("recording unusable")
	}
	placed := make([]livemask.Credential, len(credentials))
	for i, c := range credentials {
		placed[i] = c.Placed
	}
	m := livemask.Replay(placed)
	r := &Replayer{set: set, credentials: credentials, masker: m, invocations: map[string]*replayInvocation{}}
	if len(policy) > 0 {
		r.responsePolicy = policy[0]
	}
	if set.Facts["recording_version"] == "2" {
		r.numberOrdinals = map[int]string{}
		r.numberMasks = map[string]bool{}
		for _, rows := range set.Exchanges {
			for _, row := range rows {
				r.readNumberMasks(row)
			}
		}
	}
	return r, nil
}

// AddBasic registers composite forms after the declarations have been placed.
func (r *Replayer) AddBasic(user string, secrets ...string) { r.masker.AddBasic(user, secrets...) }

func (r *Replayer) Open(id string, policy ReplayInvocation) error {
	digest, err := jcs.Digest(policy.Key)
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.invocations[id]; exists {
		return errors.New("replay invocation already open")
	}
	rows := r.set.Exchanges[digest]
	r.invocations[id] = &replayInvocation{policy: policy, rows: rows, used: make([]bool, len(rows))}
	if r.servedByID == nil {
		r.servedByID = map[string]*ServedInvocation{}
	}
	r.servedByID[id] = r.registerServed(policy.Key, "")
	return nil
}

func (r *Replayer) Close(id string) { r.mu.Lock(); defer r.mu.Unlock(); delete(r.invocations, id) }

type replayRequest struct {
	Method string `json:"method"`
	Target string `json:"target"`
	Body   []byte `json:"body"`
}
type replayState struct {
	Env   string `json:"env"`
	State string `json:"state"`
}

// Match implements the relay client's playback hook. The relay has decoded the
// request body and read credential states before it asks the engine to match.
func (r *Replayer) Match(frame *relaywire.Match) (*relaywire.Playback, error) {
	var input struct {
		Request     replayRequest `json:"request"`
		Credentials []replayState `json:"credentials"`
	}
	if err := json.Unmarshal(frame.Request, &input); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	invocation := r.invocations[frame.Invocation]
	out := &relaywire.Playback{ID: frame.ID, Unmatched: true}
	if invocation == nil {
		return out, nil
	}
	want := r.normalize(input.Request, input.Credentials, invocation.policy, true)
	for i, row := range invocation.rows {
		if invocation.used[i] {
			continue
		}
		request, ok := row["request"].(strictjson.Object)
		if !ok {
			return nil, errors.New("invalid replay request")
		}
		recorded := replayRequest{Method: replayString(request["method"]), Target: replayString(request["target"]), Body: recordedBody(request)}
		states := recordedStates(row["credentials"])
		if recorded.Method == "PQLMASKED" || !reflect.DeepEqual(want, r.normalize(recorded, states, invocation.policy, false)) {
			continue
		}
		invocation.used[i] = true
		response, err := replayResponse(row, r.responsePolicy)
		if err != nil {
			return nil, err
		}
		if r.pending == nil {
			r.pending = map[string][]servedMatch{}
		}
		r.pending[frame.Invocation] = append(r.pending[frame.Invocation], servedMatch{id: frame.ID, row: row})
		out.Unmatched, out.Response = false, response
		return out, nil
	}
	return out, nil
}

func replayString(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return s
}
func replayObject(v any) strictjson.Object {
	object, ok := v.(strictjson.Object)
	if !ok {
		return nil
	}
	return object
}

func replayArray(v any) strictjson.Array {
	array, ok := v.(strictjson.Array)
	if !ok {
		return nil
	}
	return array
}

func recordedBody(message strictjson.Object) []byte {
	text := replayString(message["body"])
	if message["body_encoding"] == "base64" {
		b, err := base64.StdEncoding.DecodeString(text)
		if err == nil {
			return b
		}
		return nil
	}
	return []byte(text)
}
func recordedStates(v any) []replayState {
	values, ok := v.(strictjson.Array)
	if !ok {
		return nil
	}
	states := make([]replayState, 0, len(values))
	for _, value := range values {
		row, ok := value.(strictjson.Object)
		if ok {
			states = append(states, replayState{replayString(row["env"]), replayString(row["state"])})
		}
	}
	return states
}

type replaySignature struct {
	Method, Path, Body string
	Query              [][2]string
	States             []string
}

func (r *Replayer) normalize(request replayRequest, states []replayState, policy ReplayInvocation, canaries bool) replaySignature {
	replace := func(text string) string {
		if canaries {
			text = r.masker.ReplayText(text)
		}
		return livemask.ReplacePerGrade(text, policy.PerGrade)
	}
	target := request.Target
	if canaries && r.numberMasks != nil {
		target = r.masker.ReplayRecordingText(livemask.Text{Raw: target, Target: true}, r.numberOrdinals, r.numberMasks)
		target = livemask.ReplacePerGrade(target, policy.PerGrade)
	} else {
		target = replace(target)
	}
	path, rawQuery, _ := strings.Cut(target, "?")
	path = strings.TrimPrefix(path, "/")
	segments := strings.Split(path, "/")
	ignored := map[string]bool{}
	for _, c := range r.credentials {
		if c.Query != "" {
			ignored[c.Query] = true
		}
	}
	var pointers []string
	if policy.Key["kind"] != "server_start" {
		for _, v := range policy.Volatile {
			part, ok := v.(strictjson.Object)
			if !ok {
				continue
			}
			if name, ok := part["query"].(string); ok {
				ignored[name] = true
			}
			if pointer, ok := part["body"].(string); ok {
				pointers = append(pointers, pointer)
			}
			if n, ok := replayInteger(part["path"]); ok && n >= 0 && n < int64(len(segments)) {
				segments[n] = "{VOLATILE}"
			}
		}
	}
	query := [][2]string{}
	for _, pair := range QueryPairs(rawQuery) {
		if !ignored[pair[0]] {
			query = append(query, pair)
		}
	}
	sort.Slice(query, func(i, j int) bool {
		return query[i][0] < query[j][0] || query[i][0] == query[j][0] && query[i][1] < query[j][1]
	})
	bodyReplace := replace
	if canaries && r.numberMasks != nil {
		bodyReplace = func(text string) string {
			return livemask.ReplacePerGrade(r.masker.ReplayRecordingText(livemask.Text{Raw: text, Body: true}, r.numberOrdinals, r.numberMasks), policy.PerGrade)
		}
	}
	body := livemask.PrepareMatchingBody(request.Body, bodyReplace, pointers)
	result := replaySignature{Method: request.Method, Path: strings.Join(segments, "/"), Query: query, Body: string(body)}
	for _, c := range r.credentials {
		state := "absent"
		for _, s := range states {
			if s.Env == c.Env {
				state = s.State
				break
			}
		}
		result.States = append(result.States, state)
	}
	return result
}

func replayResponse(row strictjson.Object, policies ...livemask.HeaderPolicy) ([]byte, error) {
	// This is the relay.Response wire shape; keeping it here avoids importing
	// the relay's server and transport into pql's release dependency graph.
	var response struct {
		Status  int                 `json:"status"`
		Headers map[string][]string `json:"headers"`
		Body    []byte              `json:"body"`
		Class   string              `json:"class"`
		Closed  string              `json:"closed"`
		Cause   string              `json:"cause"`
	}
	response.Class = replayString(row["class"])
	response.Closed = replayString(row["closed"])
	if response.Class == "remote-refused" {
		for _, state := range recordedStates(row["credentials"]) {
			if state.State == "derived" {
				response.Cause = "derived_credential_refused"
				break
			}
		}
	}
	if response.Closed == "bound" {
		response.Cause = "exchange_bound"
	}
	if recorded, ok := row["response"].(strictjson.Object); ok {
		n, _ := replayInteger(recorded["status"])
		response.Status = int(n)
		response.Headers = make(map[string][]string)
		headers, ok := recorded["headers"].(strictjson.Array)
		if !ok {
			return nil, errors.New("invalid replay headers")
		}
		for _, h := range headers {
			pair, ok := h.(strictjson.Array)
			if !ok || len(pair) != 2 {
				return nil, errors.New("invalid replay header")
			}
			name, value := replayString(pair[0]), replayString(pair[1])
			policy := livemask.HeaderPolicy{}
			if len(policies) > 0 {
				policy = policies[0]
			}
			if !replayKeptHeader(name, policy) {
				value = "pqlheader"
			}
			response.Headers[strings.ToLower(name)] = append(response.Headers[strings.ToLower(name)], value)
		}
		response.Body = recordedBody(recorded)
		if response.Closed == "bound" {
			response.Body = nil
		}
		delete(response.Headers, "content-encoding")
		response.Headers["content-length"] = []string{strconv.Itoa(len(response.Body))}
		if location, ok := row["location"].(strictjson.Object); ok {
			response.Headers["location"] = []string{replayString(location["original"])}
		}
	}
	return json.Marshal(response)
}

func replayKeptHeader(name string, policy livemask.HeaderPolicy) bool {
	if livemask.KeptHeader(name, livemask.HeaderPolicy{Response: true, Kept: policy.Kept, ResponseCredentials: policy.ResponseCredentials}) {
		return true
	}
	names := append([]string{"Authorization", "Proxy-Authorization", "Cookie", "Set-Cookie"}, policy.Declared...)
	for _, n := range names {
		if strings.EqualFold(n, name) {
			return true
		}
	}
	return false
}

// QueryPairs decodes QL46 and QL56 query parameters once with RFC 3986
// semantics. A malformed parameter retains both received byte strings.
func QueryPairs(raw string) [][2]string {
	out := [][2]string{}
	if raw == "" {
		return out
	}
	for _, parameter := range strings.Split(raw, "&") {
		name, value, _ := strings.Cut(parameter, "=")
		dn, ne := url.PathUnescape(name)
		dv, ve := url.PathUnescape(value)
		if ne == nil && ve == nil {
			name, value = dn, dv
		}
		out = append(out, [2]string{name, value})
	}
	return out
}

// RequestTextPolicy supplies the placed-canary policy for in-memory request assertions.
func (r *Replayer) RequestTextPolicy() *Replayer { return r }

// ReplayRequestText uses the same versioned preparation as request matching.
func (r *Replayer) ReplayRequestText(t livemask.RequestText) string {
	if r.numberMasks != nil {
		return r.masker.ReplayRecordingRequestText(t, r.numberOrdinals, r.numberMasks)
	}
	return r.masker.ReplayText(t.Raw)
}
