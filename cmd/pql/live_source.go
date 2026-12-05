package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

type liveCommandSource struct {
	accountHome string
	p           grade.Planned
	process     unconfined.Source
	copy        throwaway.LiveCopy
	relay       *unconfined.RelayClient
	store       *livecapture.RelayStore
	config      relaywire.Config
	mu          sync.Mutex
	exchanges   map[string][]observe.Exchange
	identity    chan *relaywire.EngineResult
	summary     strictjson.Object
}

func liveObject(v any) strictjson.Object {
	m, ok := v.(strictjson.Object)
	if !ok {
		return nil
	}
	return m
}
func liveArray(v any) strictjson.Array {
	a, ok := v.(strictjson.Array)
	if !ok {
		return nil
	}
	return a
}
func liveString(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return s
}
func liveNumber(v any) int {
	n, err := strconv.Atoi(fmt.Sprint(v))
	if err != nil {
		return 0
	}
	return n
}
func liveToken() (string, error) {
	var b [16]byte
	_, err := rand.Read(b[:])
	return hex.EncodeToString(b[:]), err
}

func newLiveCommandSource(o commandOptions, p grade.Planned, w *throwaway.Workspace, masker *record.Masker, checked *unconfined.CheckedRelay) (observe.LiveSource, func() error, error) {
	if checked == nil {
		return nil, nil, &plan.Fault{Rule: "QE16", Cause: "live relay preflight copy required"}
	}
	s := &liveCommandSource{accountHome: liveAccountHome(o), p: p, process: unconfined.Source{Workspace: w}, exchanges: map[string][]observe.Exchange{}, identity: make(chan *relaywire.EngineResult, 1)}
	l := liveObject(p.Subject["live"])
	prefix, err := liveToken()
	if err != nil {
		return nil, nil, err
	}
	s.config = relaywire.Config{Mode: "live", Origin: liveString(l["origin"]), BasePath: liveString(l["base_path"]), Prefix: prefix, Bounds: relaywire.Bounds{ExchangeBytes: 8 << 20, ExchangeNanoseconds: int64(120 * time.Second), MaxHeaderBytes: 64 << 10}, PacingNanoseconds: int64(liveNumber(l["pacing_ms"])) * int64(time.Millisecond)}
	var credentials []livemask.Credential
	for _, v := range liveArray(l["credentials"]) {
		c := liveObject(v)
		loc := liveObject(c["location"])
		form := liveObject(c["form"])
		name := liveString(c["env"])
		value := os.Getenv(name)
		wire := relaywire.Credential{Env: name, Secret: c["secret"] == true, PartOf: liveString(c["part_of"]), Prefix: liveString(form["prefix"]), Alphabet: liveString(form["alphabet"]), Values: []string{value}, Scheme: liveString(loc["scheme"])}
		for _, kind := range []string{"header", "query", "body"} {
			if n, ok := loc[kind].(string); ok {
				wire.Location, wire.Name = kind, n
			}
		}
		bad, e := liveCredentialCanary(form, masker)
		if e != nil {
			return nil, nil, e
		}
		closed, e := liveCredentialCanary(form, masker)
		if e != nil {
			return nil, nil, e
		}
		wire.BadValues = []string{bad}
		s.config.Credentials = append(s.config.Credentials, wire)
		credentials = append(credentials, livemask.Credential{Value: value, Bad: []string{bad}, Extra: []string{closed}, Secret: wire.Secret, Prefix: wire.Prefix, Alphabet: wire.Alphabet})

	}
	var environment []string
	for _, v := range liveObject(l["env"]) {
		environment = append(environment, liveString(v))
	}
	for _, v := range liveArray(l["response_credentials"]) {
		if p, ok := v.(string); ok {
			s.config.ResponseBodies = append(s.config.ResponseBodies, p)
		} else if h := liveString(liveObject(v)["header"]); h != "" {
			s.config.ResponseHeaders = append(s.config.ResponseHeaders, h)
		}
	}
	if err = configureLiveSeams(o, &s.config); err != nil {
		return nil, nil, err
	}
	lm := livemask.New(credentials, environment)
	s.store, err = livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: lm, Request: livemask.HeaderPolicy{Kept: liveStrings(liveArray(l["kept_headers"]))}, Response: livemask.HeaderPolicy{Response: true, Kept: liveStrings(liveArray(l["kept_headers"])), ResponseCredentials: s.config.ResponseHeaders}, ResponseParts: s.config.ResponseBodies})
	if err != nil {
		return nil, nil, err
	}
	s.copy, err = w.StageLive(p.Binary.Path, true, p.Plan.SubjectDirectory)
	if err != nil {
		return nil, nil, err
	}
	if fmt.Sprintf("%x", s.copy.Sum) != p.Binary.Digest {
		return nil, nil, &plan.Fault{Rule: "QL21", Cause: "copy_changed"}
	}
	engine, err := os.Executable()
	if err != nil {
		return nil, nil, err
	}
	control, err := w.StageLive(engine, true, filepath.Dir(engine))
	if err != nil {
		return nil, nil, err
	}
	home, err := w.LiveHome("")
	if err != nil {
		return nil, nil, err
	}
	_, err = s.process.Calibrate(control, []string{"__pql_live_fast"}, unconfined.Settings{Home: home, AccountHome: liveAccountHome(o)}, false)
	if err != nil {
		return nil, nil, err
	}
	s.relay, err = unconfined.StartRelay(context.Background(), checked, s.config, time.Now(), s, &livemask.Adapter{Masker: lm})
	if err != nil {
		return nil, nil, err
	}
	close := func() error { return s.close() }
	if strings.HasPrefix(s.config.Origin, "http:") {
		if err = s.relay.EngineRequest(relaywire.EngineRequest{ID: "identity", Request: json.RawMessage(`{"identity":true}`)}); err != nil {
			return s, close, err
		}
		select {
		case result := <-s.identity:
			if !result.Handled {
				return s, close, &grade.Error{Code: 2, Rule: "QL10", Cause: "identity_check"}
			}
		case <-time.After(130 * time.Second):
			return s, close, &grade.Error{Code: 70, Rule: "QL29", Cause: "relay_fault"}
		}
	}
	return s, close, nil
}
func liveStrings(a strictjson.Array) []string {
	out := []string{}
	for _, v := range a {
		out = append(out, liveString(v))
	}
	return out
}
func (s *liveCommandSource) Controls() (observe.Controls, error) {
	return observe.Controls{KnownFastWithin: s.process.KnownFastWithin, PrivateCopyUnchanged: true}, nil
}
func (s *liveCommandSource) Observe(frame relaywire.Frame) error {
	if f, ok := frame.(*relaywire.Exchange); ok && f.Invocation == "identity" {
		return nil
	}
	if err := s.store.Observe(frame); err != nil {
		return err
	}
	if f, ok := frame.(*relaywire.EngineResult); ok && f.ID == "identity" {
		select {
		case s.identity <- f:
		default:
		}
	}
	f, ok := frame.(*relaywire.Exchange)
	if !ok || f.Invocation == "identity" {
		return nil
	}
	var request struct {
		Method, Target string
		Body           []byte
	}
	var response struct {
		Status int
		Body   []byte
	}
	var attr struct {
		Credentials       json.RawMessage
		RewrittenLocation string `json:"rewritten_location"`
		Ordinal           int
	}
	if err := json.Unmarshal(f.Request, &request); err != nil {
		return err
	}
	if err := json.Unmarshal(f.Response, &response); err != nil {
		return err
	}
	if err := json.Unmarshal(f.Attribution, &attr); err != nil {
		return err
	}
	u, err := url.Parse(request.Target)
	if err != nil {
		return err
	}
	query := [][2]string{}
	for n, vs := range u.Query() {
		for _, v := range vs {
			query = append(query, [2]string{n, v})
		}
	}
	sort.Slice(query, func(i, j int) bool {
		return query[i][0] < query[j][0] || query[i][0] == query[j][0] && query[i][1] < query[j][1]
	})
	var timing struct {
		Start int64
		End   *int64
	}
	if err := json.Unmarshal(f.Timing, &timing); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	xs := s.exchanges[f.Invocation]
	position := int(f.Position)
	ordinal := attr.Ordinal
	if ordinal == 0 {
		ordinal = 1
	}
	xs = append(xs, observe.Exchange{Position: position, Ordinal: ordinal, Method: request.Method, Path: u.EscapedPath(), Query: query, RequestBody: request.Body, ResponseBody: response.Body, Status: response.Status, Class: f.Class, Credentials: attr.Credentials, Started: time.Duration(timing.Start), EndKnown: timing.End != nil, Location: attr.RewrittenLocation})
	if timing.End != nil {
		xs[len(xs)-1].Ended = time.Duration(*timing.End)
	}
	s.exchanges[f.Invocation] = xs
	return nil
}
func (s *liveCommandSource) Refusal(f *relaywire.Refusal, c unconfined.RelayRefusalContext) error {
	return s.store.Refusal(f, c)
}
func (s *liveCommandSource) Match(f *relaywire.Match) (*relaywire.Playback, error) {
	return s.store.Match(f)
}

func (s *liveCommandSource) Invoke(key observe.Key, spec observe.Spec, in observe.LiveInput) (observe.Run, error) {
	if key["computation"] != nil {
		return observe.Run{}, &plan.Fault{Rule: "QE16", Cause: "U16a decision unavailable: live computation"}
	}
	raw := strictjson.Write(strictjson.Object(key))
	var err error
	sum := sha256.Sum256(raw)
	id := hex.EncodeToString(sum[:])
	segment, err := liveToken()
	if err != nil {
		return observe.Run{}, err
	}
	segment = segment[:16]
	base := fmt.Sprintf("http://127.0.0.1:%d/%s/%s", s.relay.Port(), s.config.Prefix, segment)
	context := unconfined.RelayRefusalContext{Key: raw, TargetPrefix: "/" + s.config.Prefix + "/" + segment}
	if err = s.store.OpenInvocation(id, context); err != nil {
		return observe.Run{}, err
	}
	arm := in.Stimulus
	stimulus, marshalErr := json.Marshal(arm)
	if marshalErr != nil {
		return observe.Run{}, marshalErr
	}
	frame := relaywire.Open{Invocation: id, Segment: segment, Given: in.Credentials == "supplied", NotNeeded: !spec.NeedsCredential, Discovery: key["family"] == "discovery"}
	if arm != "" && arm != "refuse" {
		frame.Stimulus = stimulus
	}
	if err = s.relay.Open(frame, context); err != nil {
		return observe.Run{}, err
	}
	words := liveArray(key["words"])
	args := liveStrings(words)

	declared := map[string]string{}
	l := liveObject(s.p.Subject["live"])
	for n, v := range liveObject(l["env"]) {
		declared[n] = liveString(v)
	}
	creds := map[string]string{}
	for _, c := range s.config.Credentials {
		creds[c.Env] = c.Values[0]
	}
	settings := unconfined.Settings{Home: spec.HomePath, AccountHome: s.accountHome, Declared: declared, Credentials: creds, NeedsCredential: in.Credentials == "supplied", BaseName: liveString(liveObject(l["base_url"])["env"]), BaseURL: base, StoreName: liveString(l["store_env"])}
	if name := liveString(s.p.Subject["store"]); name != "" {
		settings.StorePath = filepath.Join(spec.HomePath, name)
	}
	maximum := 0
	for _, v := range liveArray(l["commands"]) {
		c := liveObject(v)
		if reflect.DeepEqual(c["words"], liveObject(spec.Preimage["invocation"])["words"]) {
			maximum = liveNumber(liveObject(c["calls"])["max"])
		}
	}
	run, runErr := observeLive(&s.process, unconfined.Invocation{Copy: s.copy, Args: args, Settings: settings, Budget: unconfined.Budget{Duration: time.Duration(spec.BudgetSeconds) * time.Second, MaxCalls: maximum, Pacing: time.Duration(s.config.PacingNanoseconds)}}, s.relay, id)
	after, snapshotErr := throwaway.SnapshotHome(spec.HomePath)
	changes, unreadable := throwaway.CompareHomes(spec.Before, after)
	run.Details.Home.Unreadable = unreadable
	run.Details.Home.ControlDetected = spec.StoreControl
	for _, change := range changes {
		entry := observe.HomeChange{Path: change.Path, Kind: change.Kind, Change: change.Change}
		if change.Kind == "file" && change.Change != "removed" {
			value := change.Digest
			entry.Digest = &value
		}
		run.Details.Home.Changes = append(run.Details.Home.Changes, entry)
	}
	runErr = errors.Join(runErr, snapshotErr)
	ctx, cancel := contextWithRelayBound()
	defer cancel()
	closeErr := s.relay.Close(ctx, relaywire.Close{Invocation: id, Segment: segment})
	s.mu.Lock()
	xs := append([]observe.Exchange(nil), s.exchanges[id]...)
	s.mu.Unlock()
	// Targets include the relay segment; comparison sees paths relative to it.
	for i := range xs {
		xs[i].Path = strings.TrimPrefix(xs[i].Path, context.TargetPrefix)
	}
	for i := range xs {
		if xs[i].Location != "" {
			u, e := url.Parse(xs[i].Location)
			if e == nil {
				u.Scheme = ""
				u.Host = ""
				u.Path = strings.TrimPrefix(u.Path, context.TargetPrefix)
				xs[i].Location = u.String()
			}
		}
	}
	decide.PositionLiveExchanges(plan.Check{Mode: plan.LiveMode, Subject: plan.Object(s.p.Subject), Preimage: spec.Preimage}, xs)
	if run.Live != nil {
		run.Live.BaseURL = base
		run.Live.Exchanges = xs
	}
	err = errors.Join(runErr, closeErr)
	if err != nil {
		return run, fmt.Errorf("live invocation: %w; relay detail: %v; stderr: %s", err, errors.Unwrap(s.relay.Err()), s.relay.Stderr())
	}
	return run, nil
}
func contextWithRelayBound() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 130*time.Second)
}
func (s *liveCommandSource) close() error {
	ctx, cancel := contextWithRelayBound()
	defer cancel()
	_, err := s.relay.Stop(ctx)
	s.store.End(err)
	final, e := s.store.Finalize()
	exchanges, refusals := strictjson.Array{}, strictjson.Array{}
	counts := map[string]int{}
	for _, raw := range final.Exchanges {
		v, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: 16 << 20, Depth: 100, NumberChars: 1024, ExponentDigits: 6}, nil)
		if !ok {
			return errors.Join(err, e, fmt.Errorf("invalid finalized exchange"))
		}
		counts[liveString(liveObject(v)["class"])]++
	}
	for _, class := range []string{"injected", "unmatched", "foreign", "remote-failed", "remote-refused", "answered"} {
		if n := counts[class]; n > 0 {
			exchanges = append(exchanges, strictjson.Object{"class": class, "count": strictjson.Number(strconv.Itoa(n))})
		}
	}
	counts = map[string]int{}
	for _, raw := range final.Refusals {
		v, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: 16 << 20, Depth: 100, NumberChars: 1024, ExponentDigits: 6}, nil)
		if !ok {
			return errors.Join(err, e, fmt.Errorf("invalid finalized refusal"))
		}
		counts[liveString(liveObject(v)["rule"])]++
	}
	for _, rule := range []string{"QL29", "QL34", "QL44"} {
		if n := counts[rule]; n > 0 {
			refusals = append(refusals, strictjson.Object{"rule": rule, "count": strictjson.Number(strconv.Itoa(n))})
		}
	}
	s.summary = strictjson.Object{"exchanges": exchanges, "refusals": refusals, "complete": final.Inputs.Complete && !final.Unusable && !final.MaskingUnconfirmed, "recording_digest": nil, "refusals_not_kept": strictjson.Number(strconv.FormatUint(final.RefusalsNotKept, 10))}
	return errors.Join(err, e)
}
func (s *liveCommandSource) LiveSummary() strictjson.Object { return s.summary }
