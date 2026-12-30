package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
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
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

// liveRelayBound is QL42's barrier/identity bound; package tests shorten it.
var liveRelayBound = 130 * time.Second

// liveOpenBound bounds Open acknowledgement independently of Close and identity.
var liveOpenBound = 130 * time.Second

type liveCommandSource struct {
	steeringRelayEnded bool

	steeringReportOrder []bool // true for a refusal, false for an exchange

	steeringReportObserver  func([]relaywire.Exchange, []relaywire.Refusal)
	steeringObserverSegment string

	steeringEvidence  func(string)
	mixed             bool
	conformanceClosed bool
	conformanceOnce   sync.Once
	conformanceError  error
	steeringStore     *livecapture.RelayStore
	steeringExchanges []relaywire.Exchange
	steeringRefusals  []relaywire.Refusal
	summaryError      error
	enumContext       func(time.Duration) (context.Context, context.CancelFunc)
	keyLeaks          *keyLeakCollector
	closeOnce         sync.Once
	closeError        error
	mcpReady          map[string]chan struct{}
	mcpValues         map[string]string
	cliValues         map[string]string
	mcpUnattributed   map[string]bool
	mcpSessions       map[string]*liveMCPSession
	mcpCopy           throwaway.LiveCopy
	writer            *recording.Writer
	replay            *recording.Replayer
	replaySet         *recording.ReplaySet
	replayValues      map[string]string
	recordingError    error
	canaryFirst       *observe.Exchange
	gradeID           string
	final             livecapture.RelayStoreResult
	accountHome       string
	p                 grade.Planned
	process           unconfined.Source
	copy              throwaway.LiveCopy
	relay             *unconfined.RelayClient
	store             *livecapture.RelayStore
	config            relaywire.Config
	placeCredentials  func(string, map[string]string)
	streamMasker      *record.Masker
	mu                sync.Mutex
	exchanges         map[string][]observe.Exchange
	identity          chan *relaywire.EngineResult
	summary           strictjson.Object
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

type liveIdentityRefusal struct {
	err  *grade.Error
	sent bool
}

func (e *liveIdentityRefusal) Error() string          { return e.err.Error() }
func (e *liveIdentityRefusal) Unwrap() error          { return e.err }
func (e *liveIdentityRefusal) IdentityCallSent() bool { return e.sent }

func newLiveCommandSource(o commandOptions, p grade.Planned, w *throwaway.Workspace, masker *record.Masker, checked *unconfined.CheckedRelay) (observe.LiveSource, func() error, error) {
	return newCommandSource(o, p, w, masker, checked, nil)
}

// newReplayCommandSource shares live launch, relay and observation machinery.
// The command front end supplies the usable set after its ordered refusals.
func newReplayCommandSource(o commandOptions, p grade.Planned, w *throwaway.Workspace, masker *record.Masker, checked *unconfined.CheckedRelay, set *recording.ReplaySet) (observe.LiveSource, func() error, error) {
	if set == nil {
		return nil, nil, fmt.Errorf("recording unusable")
	}
	return newCommandSource(o, p, w, masker, checked, set)
}

func newCommandSource(o commandOptions, p grade.Planned, w *throwaway.Workspace, masker *record.Masker, checked *unconfined.CheckedRelay, set *recording.ReplaySet) (observe.LiveSource, func() error, error) {
	if checked == nil {
		return nil, nil, &plan.Fault{Rule: "QE16", Cause: "live relay preflight copy required"}
	}
	s := &liveCommandSource{conformanceClosed: !slices.Contains(p.Plan.Scopes, rulebook.ConformanceScope), accountHome: liveAccountHome(o), p: p, process: unconfined.Source{Workspace: w}, exchanges: map[string][]observe.Exchange{}, identity: make(chan *relaywire.EngineResult, 1)}
	var config relaywire.Config
	var storeConfig livecapture.RelayStoreConfig
	var err error
	if set != nil {
		config, storeConfig, s.replay, err = buildReplayConfig(o, p, masker, set)
		s.replaySet = set
		s.replayValues = map[string]string{}
	} else {
		config, storeConfig, err = buildLiveConfig(o, p, masker)
	}
	if err != nil {
		return nil, nil, err
	}
	storeConfig.DisableSetBound = o.RecordTo == ""
	storeConfig.SetLimit = o.RecordingLimit
	s.keyLeaks = newKeyLeakCollector(config, storeConfig.LeakMasker)
	if p.SeedDirectory != "" {
		scan, scanErr := throwaway.ScanLiveSeed(p.SeedDirectory, throwaway.LiveScanOptions{StoreMax: int64(liveNumber(liveObject(p.Subject["live"])["store_max_bytes"])), Visit: func(_ string, b []byte, _ uint32) { s.keyLeaks.response(string(b)) }})
		s.keyLeaks.facts.ScanBound = scanErr != nil || scan.Unreadable || scan.BoundReached
		s.keyLeaks.facts.ScanDetails = append(s.keyLeaks.facts.ScanDetails, scan.LiveDetails...)
		if scanErr != nil {
			s.keyLeaks.facts.ScanDetails = append(s.keyLeaks.facts.ScanDetails, "seed scan could not finish")
		}
	}
	if set == nil {
		s.cliValues = map[string]string{}
		for _, v := range liveArray(liveObject(p.Subject["live"])["commands"]) {
			command := liveObject(v)
			if liveObject(command["per_grade_arg"])["flag"] != nil {
				value, e := liveToken()
				if e != nil {
					return nil, nil, e
				}
				s.cliValues[string(strictjson.Write(command["words"]))] = "pql-" + value
			}
		}
		s.mcpValues = map[string]string{}
		for _, v := range liveArray(liveObject(liveObject(p.Subject["live"])["mcp"])["tools"]) {
			tool := liveObject(v)
			if liveObject(tool["per_grade_arg"])["argument"] != nil {
				value, e := liveToken()
				if e != nil {
					return nil, nil, e
				}
				s.mcpValues[liveString(tool["name"])] = "pql-" + value
			}
		}
	}
	s.streamMasker = masker
	s.config = config
	s.placeCredentials = storeConfig.PlaceCredentials
	s.store, err = livecapture.NewRelayStore(storeConfig)
	if err != nil {
		return nil, nil, err
	}
	if s.conformanceClosed {
		if err := s.finishStore(nil); err != nil {
			return nil, nil, err
		}
	}
	if slices.Contains(p.Plan.Scopes, rulebook.SteeringScope) {
		s.mixed = len(p.Plan.Scopes) > 1
		trialConfig := storeConfig
		trialConfig.DisableSetBound = true
		trialConfig.SteeringTransient = true
		s.steeringStore, err = livecapture.NewRelayStore(trialConfig)
		if err != nil {
			return nil, nil, err
		}
	}
	lm := storeConfig.Masker
	s.copy = p.LiveBinary
	s.mcpCopy = s.copy
	if p.MCPExecutable != nil {
		s.mcpCopy = p.LiveMCP
		changed, e := s.mcpCopy.Changed()
		if e != nil || changed || fmt.Sprintf("%x", s.mcpCopy.Sum) != p.MCPExecutable.Digest {
			return nil, nil, &plan.Fault{Rule: "QL21", Cause: "copy_changed"}
		}
	}

	changed, copyErr := s.copy.Changed()
	if !(set != nil && p.Binary.Path == "" && p.Binary.Digest == "") && (copyErr != nil || changed || fmt.Sprintf("%x", s.copy.Sum) != p.Binary.Digest) {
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
	_, err = s.process.Calibrate(control, []string{"__pql_live_fast"}, unconfined.Settings{Home: home, AccountHome: liveAccountHome(o)}, liveKnownFastOver(o))
	if err != nil {
		return nil, nil, err
	}
	startRelay := unconfined.StartRelay
	if s.steeringStore != nil {
		startRelay = unconfined.StartSteeringRelay
	}
	s.relay, err = startRelay(context.Background(), checked, s.config, time.Now(), s, &livemask.Adapter{Masker: lm})
	if err != nil {
		return nil, nil, err
	}
	close := func() error { return s.close() }
	if set == nil && strings.HasPrefix(s.config.Origin, "http:") {
		if err = s.relay.EngineRequest(relaywire.EngineRequest{ID: "identity", Request: json.RawMessage(`{"identity":true}`)}); err != nil {
			return s, close, err
		}
		select {
		case result := <-s.identity:
			if !result.Handled {
				return s, close, &liveIdentityRefusal{err: &grade.Error{Code: 2, Rule: "QL10", Cause: "identity_check"}, sent: true}
			}
		case <-s.relay.Faulted():
			return s, close, s.relay.Err()
		case <-time.After(liveRelayBound):
			return s, close, &grade.Error{Code: 70, Rule: "QL29", Cause: "relay_fault"}
		}
	}
	if set != nil {
		if strings.HasPrefix(s.config.Origin, "http:") && !set.LoopbackIdentity() {
			refusal := &grade.Error{Code: 2, Rule: "QL10", Cause: "identity_check"}
			if closeErr := s.close(); closeErr != nil {
				return nil, nil, errors.Join(refusal, closeErr)
			}
			return nil, nil, refusal
		}
		return s, close, nil
	}
	s.gradeID, err = liveToken()
	if err != nil {
		return s, close, err
	}
	if o.RecordTo != "" {
		enginePath, pathErr := w.EnginePath()
		if pathErr != nil {
			return s, close, pathErr
		}
		s.writer, err = recording.CreateStarted(enginePath, s.gradeID, o.RecordTo, strings.HasPrefix(s.config.Origin, "http:"), liveSyntheticEligible(p.Subject, p.LiveBindings), recording.Config{SetLimit: o.RecordingLimit, ApprovedTarget: p.RecordTo})
		if err != nil {
			s.gradeID = ""
			// A location race is a refusal, not a relay end. Stop the relay
			// before the grade's group cleanup so that cleanup cannot replace
			// QL24's exit 2 with a transport fault.
			refusal := &liveIdentityRefusal{err: &grade.Error{Code: 2, Rule: "QL24", Cause: "recording_location"}, sent: strings.HasPrefix(s.config.Origin, "http:")}
			if closeErr := s.close(); closeErr != nil {
				return s, close, errors.Join(refusal, closeErr)
			}
			return s, close, refusal
		}
		facts := s.recordingFacts()
		s.store.AccountFile(uint64(len(facts)))
		s.recordingError = s.writer.Write("facts.json", facts, recording.NoTraffic)
	}
	return s, close, nil
}
func buildLiveConfig(o commandOptions, p grade.Planned, masker *record.Masker) (relaywire.Config, livecapture.RelayStoreConfig, error) {
	return buildLiveConfigWithCanary(o, p, masker, liveCredentialCanary)
}

func buildLiveConfigWithCanary(o commandOptions, p grade.Planned, masker *record.Masker, draw func(strictjson.Object, *record.Masker, ...string) (string, error)) (relaywire.Config, livecapture.RelayStoreConfig, error) {
	return buildLiveConfigPolicy(o, p, masker, draw, false)
}

func buildLiveConfigPolicy(o commandOptions, p grade.Planned, masker *record.Masker, draw func(strictjson.Object, *record.Masker, ...string) (string, error), replay bool) (relaywire.Config, livecapture.RelayStoreConfig, error) {
	l := liveObject(p.Subject["live"])
	prefix, err := liveToken()
	if err != nil {
		return relaywire.Config{}, livecapture.RelayStoreConfig{}, err
	}
	config := relaywire.Config{Mode: "live", Origin: liveString(l["origin"]), BasePath: liveString(l["base_path"]), Prefix: prefix, Bounds: relaywire.Bounds{ExchangeBytes: 8 << 20, ExchangeNanoseconds: int64(120 * time.Second), MaxHeaderBytes: 64 << 10}, PacingNanoseconds: int64(liveNumber(l["pacing_ms"])) * int64(time.Millisecond)}
	var credentials []livemask.Credential
	used := map[string]bool{}
	for _, v := range liveArray(l["credentials"]) {
		used[p.LiveBindings[liveString(liveObject(v)["env"])]] = true
	}
	for _, v := range liveArray(l["credentials"]) {
		c := liveObject(v)
		loc := liveObject(c["location"])
		form := liveObject(c["form"])
		name := liveString(c["env"])
		if replay && name == "" {
			credentials = append(credentials, livemask.Credential{Secret: c["secret"] == true})
			continue
		}
		value := p.LiveBindings[name]
		wire := relaywire.Credential{Env: name, Secret: c["secret"] == true, PartOf: liveString(c["part_of"]), Prefix: liveString(form["prefix"]), Alphabet: liveString(form["alphabet"]), Values: []string{value}, Scheme: liveString(loc["scheme"])}
		for _, kind := range []string{"header", "query", "cookie"} {
			if n, ok := loc[kind].(string); ok {
				wire.Location, wire.Name = kind, n
			}
		}

		credential := livemask.Credential{Value: value, Secret: wire.Secret, Prefix: wire.Prefix, Alphabet: wire.Alphabet}
		if wire.Secret {
			if replayBadKeysPlaced(p) {
				bad, e := drawLiveCanary(form, func() (string, error) { return draw(form, masker, name) }, used)
				if e != nil {
					return relaywire.Config{}, livecapture.RelayStoreConfig{}, e
				}
				wire.BadValues = []string{bad}
				credential.Bad = []string{bad}
			}
			closed, e := drawLiveCanary(form, func() (string, error) { return draw(form, masker, name) }, used)
			if e != nil {
				return relaywire.Config{}, livecapture.RelayStoreConfig{}, e
			}
			credential.Extra = []string{closed}
			wire.ClosedValue = closed
		}
		config.Credentials = append(config.Credentials, wire)
		credentials = append(credentials, credential)

	}
	var environment []string
	for _, v := range liveObject(l["env"]) {
		environment = append(environment, liveString(v))
	}
	for _, v := range liveArray(l["response_credentials"]) {
		if p, ok := v.(string); ok {
			config.ResponseBodies = append(config.ResponseBodies, p)
		} else if h := liveString(liveObject(v)["header"]); h != "" {
			config.ResponseHeaders = append(config.ResponseHeaders, h)
		}
	}
	if err = configureLiveSeams(o, &config); err != nil {
		return relaywire.Config{}, livecapture.RelayStoreConfig{}, err
	}

	lm := masker.Live()
	if lm == nil {
		lm = livemask.New(credentials, environment)
		masker.SetLive(lm)
	} else {
		lm.AddCredentials(credentials)
	}
	policy := liveRequestPolicy(config.Credentials)
	registerLiveBasic(lm, config.Credentials, credentials)
	var scanValues []string
	for _, c := range credentials {
		if c.Secret {
			for _, v := range append(append([]string{c.Value}, c.Bad...), c.Extra...) {
				if len(v) >= 8 {
					scanValues = append(scanValues, v)
				}
			}
		}
	}
	leakMasker := lm.Subset(scanValues)
	placements := &livePlacements{}
	return config, livecapture.RelayStoreConfig{Masker: lm, Request: policy, QueryLocations: liveQueryLocations(config.Credentials), LeakMasker: leakMasker, Locations: liveRequestLocations(config.Credentials, placements.get), PlaceCredentials: placements.set, Response: livemask.HeaderPolicy{Response: true, Kept: liveStrings(liveArray(l["kept_headers"])), ResponseCredentials: config.ResponseHeaders}, ResponseParts: config.ResponseBodies}, nil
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
	if f, ok := frame.(*relaywire.CheckpointDone); ok {
		if err := s.store.Observe(&relaywire.Final{DroppedPlaybacks: f.DroppedPlaybacks, UnreadableHeaders: f.UnreadableHeaders}); err != nil {
			return err
		}
		s.mu.Lock()
		s.conformanceClosed = true
		s.mu.Unlock()
		return nil
	}

	var trialID string
	switch f := frame.(type) {
	case *relaywire.Refusal:
		facts, err := relaywire.ParseRefusalFacts(f)
		if err != nil {
			return err
		}
		trialID = facts.Invocation
	case *relaywire.ExchangeOpen:
		trialID = f.Invocation
	case *relaywire.ExchangeClose:
		trialID = f.Invocation
	case *relaywire.Closed:
		trialID = f.Invocation
	}
	if strings.HasPrefix(trialID, "trial:") && s.steeringStore != nil {
		return s.steeringStore.Observe(frame)
	}
	if f, ok := frame.(*relaywire.Fault); ok && strings.HasPrefix(f.Invocation, "trial:") {
		s.mu.Lock()
		report := s.steeringEvidence
		s.mu.Unlock()
		if f.Cause == "unknown relay invocation" {
			return &steeringEngineFault{&relaywire.InvocationFault{Invocation: f.Invocation, Cause: f.Cause}}
		}
		if report != nil {
			if f.Cause == "recording_bound" {
				report("request_bound")
			} else {
				report("gateway_failure")
			}
		}
		if s.steeringStore != nil {
			return s.steeringStore.Observe(frame)
		}
		return nil
	}

	if f, ok := frame.(*relaywire.Exchange); ok && strings.HasPrefix(f.Invocation, "trial:") {
		if s.steeringStore != nil {
			if err := s.steeringStore.Observe(frame); err != nil {
				return err
			}
		}
		s.mu.Lock()
		s.steeringExchanges = append(s.steeringExchanges, *f)
		s.steeringReportOrder = append(s.steeringReportOrder, false)
		observer := s.steeringReportObserver
		segment := s.steeringObserverSegment
		s.mu.Unlock()
		if observer != nil && strings.HasPrefix(f.Invocation, "trial:"+segment) {
			observer([]relaywire.Exchange{*f}, nil)
		}
		if s.steeringStore != nil {
			return s.steeringStore.LearnedEnd()
		}
	}
	if f, ok := frame.(*relaywire.EngineResult); ok {
		s.mu.Lock()
		ready := s.mcpReady[f.ID]
		if ready != nil {
			delete(s.mcpReady, f.ID)
			close(ready)
		}
		s.mu.Unlock()
		if ready != nil {
			return nil
		}
	}
	if f, ok := frame.(*relaywire.EngineResult); ok && f.ID == "identity" {
		select {
		case s.identity <- f:
		default:
		}
	}
	s.mu.Lock()
	closed := s.conformanceClosed
	s.mu.Unlock()
	if closed {
		return nil
	}
	if f, ok := frame.(*relaywire.Exchange); ok && f.Invocation == "identity" {
		return nil
	}
	if f, ok := frame.(*relaywire.Exchange); ok && s.keyLeaks != nil {
		s.keyLeaks.exchange(f, s.config)
	}
	if err := s.store.Observe(frame); err != nil {
		return err
	}
	if s.store.Inputs().RecordingBound {
		s.mu.Lock()
		clear(s.exchanges)
		s.mu.Unlock()
	}
	if _, refusal := frame.(*relaywire.Refusal); !refusal {
		if err := s.store.LearnedEnd(); err != nil {
			return err
		}
	}
	f, ok := frame.(*relaywire.Exchange)
	if !ok || f.Invocation == "identity" || s.store.Inputs().RecordingBound {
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
		TransportCause    string `json:"transport_cause"`
		Closed            string
		Cause             string
		Credentials       json.RawMessage
		RewrittenLocation string `json:"rewritten_location"`
		OriginalLocation  string `json:"original_location"`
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
	if s.replay != nil {
		if err := s.replay.ObserveServed(f); err != nil {
			return err
		}
	}
	query := recording.QueryPairs(u.RawQuery)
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
	xs = append(xs, observe.Exchange{TransportCause: attr.TransportCause, Canary: f.Canary, Position: position, Ordinal: ordinal, Method: request.Method, Path: u.EscapedPath(), Query: query, RequestBody: request.Body, ResponseBody: response.Body, Status: response.Status, Class: f.Class, Closed: attr.Closed, Cause: attr.Cause, Credentials: attr.Credentials, Started: time.Duration(timing.Start), EndKnown: timing.End != nil, Location: attr.RewrittenLocation, OriginalLocation: attr.OriginalLocation})
	if timing.End != nil {
		xs[len(xs)-1].Ended = time.Duration(*timing.End)
	}
	s.exchanges[f.Invocation] = xs
	return nil
}
func (s *liveCommandSource) Refusal(f *relaywire.Refusal, c unconfined.RelayRefusalContext) error {
	s.mu.Lock()
	var trialRefusal struct{ Invocation string }
	if err := json.Unmarshal(f.Record, &trialRefusal); err != nil {
		s.mu.Unlock()
		return err
	}
	if strings.HasPrefix(trialRefusal.Invocation, "trial:") {
		s.steeringRefusals = append(s.steeringRefusals, *f)
		s.steeringReportOrder = append(s.steeringReportOrder, true)
		observer := s.steeringReportObserver
		segment := s.steeringObserverSegment
		s.mu.Unlock()
		if observer != nil && strings.HasPrefix(trialRefusal.Invocation, "trial:"+segment) {
			observer(nil, []relaywire.Refusal{*f})
		}
		if s.steeringStore != nil {
			return s.steeringStore.Refusal(f, c)
		}
	} else {
		closed := s.conformanceClosed
		s.mu.Unlock()
		if closed {
			return nil
		}
	}
	if err := s.store.Refusal(f, c); err != nil {
		return err
	}
	facts, err := relaywire.ParseRefusalFacts(f)
	if err != nil {
		return err
	}
	if !facts.Incomplete && (facts.Rule == "QL29" || facts.Rule == "QL34") {
		var detail struct {
			Server     string
			Running    []string
			Invocation string
		}
		if err := json.Unmarshal(f.Record, &detail); err != nil {
			return err
		}
		s.mu.Lock()
		if s.mcpUnattributed == nil {
			s.mcpUnattributed = map[string]bool{}
		}
		attributed := false
		for _, id := range detail.Running {
			attributed = attributed || id == detail.Invocation && id != ""
		}
		if facts.Rule == "QL29" && attributed {
			s.exchanges[detail.Invocation] = append(s.exchanges[detail.Invocation], observe.Exchange{Refusal: "QL29"})
			s.mu.Unlock()
			return s.store.LearnedEnd()
		}
		if detail.Server != "" {
			s.mcpUnattributed[detail.Server] = true
		}
		for _, id := range detail.Running {
			s.mcpUnattributed[id] = true
		}
		if detail.Invocation != "" {
			s.mcpUnattributed[detail.Invocation] = true
		}
		s.mu.Unlock()
	}

	if facts.Rule == "QL44" {
		s.mu.Lock()
		s.exchanges[facts.Invocation] = append(s.exchanges[facts.Invocation], observe.Exchange{Refusal: "QL44"})
		s.mu.Unlock()
	}
	return s.store.LearnedEnd()
}
func (s *liveCommandSource) Match(f *relaywire.Match) (*relaywire.Playback, error) {
	return s.store.Match(f)
}

func (s *liveCommandSource) Invoke(key observe.Key, spec observe.Spec, in observe.LiveInput) (result observe.Run, invokeErr error) {
	if spec.HomeUnavailable {
		return unreadableHomeRun(spec), nil
	}
	defer func() {
		invokeErr = errors.Join(invokeErr, s.positionReplayServed(key, result))
	}()

	if s.replay != nil && key["computation"] == nil {
		if key["kind"] == "tool_call" {
			s.replay.RegisterInvocation(liveObject(key["start"]), spec.HomePath)
		}
		s.replay.RegisterInvocation(strictjson.Object(key), spec.HomePath)
	}
	if err := validateLiveCredentialValues(s.config, in); err != nil {
		return observe.Run{}, err
	}
	if s.store != nil {
		if err := s.store.LearnedEnd(); err != nil {
			return observe.Run{}, err
		}
	}
	if s.process.Workspace != nil && spec.HomePath != "" {
		_, e := s.process.Workspace.ResolveHome(spec.HomePath)
		if errors.Is(e, throwaway.ErrWorkspaceUnavailable) {
			return unreadableHomeRun(spec), nil
		}
		if e != nil {
			return observe.Run{}, e
		}
	}
	if key["kind"] == "server_start" || key["kind"] == "tool_call" {
		return s.invokeMCP(key, spec, in)
	}
	if key["computation"] != nil {
		return s.invokeComputation(key, spec, in)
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
	if in.Stimulus == "closed_port" {
		base, err = closedPortBase(s.config.BasePath, segment)
		if err != nil {
			return observe.Run{}, err
		}
	}
	context := unconfined.RelayRefusalContext{Key: raw, TargetPrefix: "/" + s.config.Prefix + "/" + segment}
	placed := livePlaced(s.config, key, spec, in)
	words := append(strictjson.Array{}, liveArray(key["words"])...)
	if s.replay == nil {
		declaration := replayDeclaration(strictjson.Object(key), spec.Preimage, strictjson.Object(s.p.Subject))
		flag := liveString(liveObject(declaration["per_grade_arg"])["flag"])
		if value := s.cliValues[string(strictjson.Write(declaration["words"]))]; flag != "" && value != "" {
			for i, word := range words {
				if word == flag+"={PER_GRADE}" {
					words[i] = flag + "=" + value
				}
			}
		}
	}
	if s.replay != nil {
		words, _, err = replayArguments(strictjson.Object(key), spec.Preimage, strictjson.Object(s.p.Subject), s.replaySet, s.replayValues)
		if err != nil {
			return observe.Run{}, err
		}
	}
	if s.replay != nil {
		policy := s.replayInvocationPolicy(strictjson.Object(key), spec.Preimage)
		if err = s.replay.Open(id, policy); err != nil {
			return observe.Run{}, err
		}
		defer s.replay.Close(id)
	}
	if s.keyLeaks != nil && liveInvocationSubject(key) {
		s.keyLeaks.subject(id)
	}
	if s.placeCredentials != nil {
		s.placeCredentials(id, placed)
	}
	if err = s.store.OpenInvocation(id, context); err != nil {
		return observe.Run{}, err
	}
	arm := in.Stimulus
	stimulus, marshalErr := json.Marshal(arm)
	if marshalErr != nil {
		return observe.Run{}, marshalErr
	}
	frame := relaywire.Open{Invocation: id, Segment: segment, Given: in.Credentials == "supplied" || in.Credentials == "canary", Command: string(strictjson.Write(liveInvocationWords(plan.Object(s.p.Subject), key, spec))), NotNeeded: !spec.NeedsCredential, Discovery: key["family"] == "discovery"}
	if arm != "" && arm != "refuse" {
		frame.Stimulus = stimulus
	}
	if key["kind"] == "enumeration" {
		frame.Engine = true
	}
	if err = s.openReady(frame, context); err != nil {
		return observe.Run{}, err
	}
	args := liveStrings(words)

	declared := map[string]string{}
	l := liveObject(s.p.Subject["live"])
	for n, v := range liveObject(l["env"]) {
		declared[n] = liveString(v)
	}
	creds := liveCredentialValues(s.config, in)
	settings := unconfined.Settings{Home: spec.HomePath, AccountHome: s.accountHome, Declared: declared, Credentials: creds, NeedsCredential: liveNeedsCredential(key, spec, in), BaseName: liveString(liveObject(l["base_url"])["env"]), BaseURL: base, StoreName: liveString(l["store_env"])}
	if name := liveString(s.p.Subject["store"]); name != "" {
		settings.StorePath = filepath.Join(spec.HomePath, name)
	}
	maximum := 0
	for _, v := range liveArray(l["commands"]) {
		c := liveObject(v)
		if reflect.DeepEqual(c["words"], liveInvocationWords(plan.Object(s.p.Subject), key, spec)) {
			maximum = liveNumber(liveObject(c["calls"])["max"])
		}
	}
	var run observe.Run
	var runErr error
	if key["kind"] == "enumeration" {
		run, runErr = s.invokeEnumeration(id, segment, spec, in)
	} else {
		run, runErr = observeLive(&s.process, unconfined.Invocation{Copy: s.copy, Args: args, Settings: settings, Budget: unconfined.Budget{Duration: time.Duration(spec.BudgetSeconds) * time.Second, MaxCalls: maximum, Pacing: time.Duration(s.config.PacingNanoseconds)}}, s.relay, id)
	}
	if liveInvocationSubject(key) {
		s.CaptureKeyLeakInvocation(key, spec, in, run)
	}
	s.store.LearnText(string(run.Stdout))
	s.store.LearnText(string(run.Stderr))
	after, snapshotErr := throwaway.SnapshotHome(spec.HomePath, s.process.Workspace)
	changes, unreadable := throwaway.CompareLiveHomes(spec.Before, after)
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
	delete(s.exchanges, id)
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
		s.applyRelayInputs(run.Live, id)
		s.requestPolicy(run.Live)
		run.Live.BaseURL = base
		run.Live.Exchanges = xs
		if in.Stimulus == "canary_bad_key" {
			basic := false
			for _, c := range s.config.Credentials {
				basic = basic || c.PartOf != ""
			}
			if basic {
				if s.canaryFirst == nil {
					for i := range xs {
						if xs[i].Class == "answered" || xs[i].Class == "remote-failed" || xs[i].Class == "remote-refused" {
							first := xs[i]
							s.canaryFirst = &first
							break
						}
					}
				}
				run.Live.CanaryFirst = s.canaryFirst
			}
		}
	}
	var scoped *unconfined.RelayInvocationFault
	if errors.As(closeErr, &scoped) {
		closeErr = nil
	}
	err = s.invocationEnd(runErr, closeErr)
	if err != nil {
		return run, fmt.Errorf("live invocation: %w; relay detail: %v; stderr: %s", err, errors.Unwrap(s.relay.Err()), s.relay.Stderr())
	}
	return run, nil
}

// invocationEnd keeps stream learning independent of a close acknowledgement:
// the acknowledgement may carry the same end, but need not do so.
func (s *liveCommandSource) invocationEnd(runErr, closeErr error) error {
	return errors.Join(s.store.LearnedEnd(), runErr, closeErr)
}
func contextWithRelayBound() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), liveRelayBound)
}
func (s *liveCommandSource) close() error {
	s.closeOnce.Do(func() { s.closeError = s.closeRelay() })
	return s.closeError
}
func (s *liveCommandSource) closeRelay() error {
	mcpErr := s.CloseMCP()
	defer func() { s.mu.Lock(); clear(s.exchanges); s.mu.Unlock() }()
	ctx, cancel := contextWithRelayBound()
	defer cancel()
	_, err := s.relay.Stop(ctx)
	var steeringErr error
	if s.steeringStore != nil {
		s.steeringStore.End(err)
		_, steeringErr = s.steeringStore.Finalize()
	}
	if s.conformanceClosed {
		if s.steeringRelayEnded {
			err = steeringRelayCloseError(err, s.relay.Err())
		}
		return errors.Join(mcpErr, steeringErr, err)
	}
	return errors.Join(mcpErr, steeringErr, s.finishStore(err))
}

func (s *liveCommandSource) finishStore(err error) error {
	s.store.End(err)
	final, e := s.store.Finalize()
	s.finishRecording(final, e, err)
	// A relay end already stored as a steering run row still reaches the judge.
	if s.steeringRelayEnded {
		err = steeringRelayCloseError(err, s.relay.Err())
	}
	return errors.Join(err, e, s.store.LearnedEnd())
}

func (s *liveCommandSource) finishRecording(final livecapture.RelayStoreResult, e, stopErr error) {
	s.final = final
	s.summary = liveStoreSummary(final)
	if s.replaySet != nil {
		s.summary = replayStoreSummary(final, stopErr)
	}
	if e == nil {
		s.writeRecordingTraffic()
	}
}

func liveStoreSummary(final livecapture.RelayStoreResult) strictjson.Object {
	exchanges, refusals := strictjson.Array{}, strictjson.Array{}
	counts := final.ClassCounts
	for _, class := range []string{"injected", "unmatched", "foreign", "remote-failed", "remote-refused", "answered"} {
		if n := counts[class]; n > 0 {
			exchanges = append(exchanges, strictjson.Object{"class": class, "count": strictjson.Number(strconv.FormatUint(n, 10))})
		}
	}
	counts = final.RuleCounts
	for _, rule := range []string{"QL29", "QL34", "QL44"} {
		if n := counts[rule]; n > 0 {
			refusals = append(refusals, strictjson.Object{"rule": rule, "count": strictjson.Number(strconv.FormatUint(n, 10))})
		}
	}
	return strictjson.Object{"exchanges": exchanges, "refusals": refusals, "complete": final.Inputs.Complete && !final.Unusable && !final.MaskingUnconfirmed, "recording_digest": nil, "refusals_not_kept": strictjson.Number(strconv.FormatUint(final.RefusalsNotKept, 10))}
}

// Replay completeness records an early end, independently of recording usability.
func replayStoreSummary(final livecapture.RelayStoreResult, err error) strictjson.Object {
	summary := liveStoreSummary(final)
	summary["complete"] = err == nil && !final.Inputs.RelayFault && !final.Inputs.CallerEnd && !final.Inputs.LearnedBound
	return summary
}
func (s *liveCommandSource) LiveSummary() strictjson.Object {
	if s.summary == nil {
		s.summary = strictjson.Object{}
	}
	summary := s.summary
	summary["cost_report"] = nil
	if s.relay != nil && s.replaySet == nil {
		observations := []grade.CallCount{}
		for id, n := range s.relay.CallSnapshot() {
			if strings.HasPrefix(id, "trial:") {
				continue
			}
			target := strictjson.Object{"engine": "identity_check"}
			if id != "identity" {
				window, context := s.relay.CallWindow(id)
				key, err := liveCostKey(context.Key)
				if err != nil {
					s.summaryError = err
					return summary
				}
				target = liveCostTarget(window, key, plan.Object(s.p.Subject))
			}
			observations = append(observations, grade.CallCount{Target: target, Calls: n})
		}
		price := "0"
		live := liveObject(s.p.Subject["live"])
		for _, v := range liveArray(s.p.StatedPlan["invocations"]) {
			row := liveObject(v)
			if string(strictjson.Write(liveObject(row["target"])["words"])) == string(strictjson.Write(liveObject(live["sync"])["command"])) {
				price = liveString(row["cost_per_call"])
			}
		}
		report, err := grade.CostReport(s.p.StatedPlan, price, liveArray(liveObject(live["mcp"])["tools"]), observations)
		s.summaryError = err
		if err != nil {
			return summary
		}
		summary["cost_report"] = report
	}
	return summary
}

func (s *liveCommandSource) LiveSummaryError() error { return s.summaryError }

func liveCostKey(data []byte) (strictjson.Object, error) {
	// Open already validated this key. Decode only the attribution field;
	// deeply nested tool arguments do not limit whether a call is counted.
	var key *struct {
		Tool string `json:"tool"`
	}
	if err := json.Unmarshal(data, &key); err != nil {
		return nil, fmt.Errorf("invalid validated relay key: %w", err)
	}
	if key == nil {
		return nil, fmt.Errorf("invalid validated relay key: null")
	}
	return strictjson.Object{"tool": key.Tool}, nil
}

// liveCostTarget names the declaration that owns a window, independently of
// the actual arguments passed to an authored invocation.
func liveCostTarget(window relaywire.Open, key strictjson.Object, subject plan.Object) strictjson.Object {
	switch {
	case window.Engine:
		return strictjson.Object{"engine": "enumeration"}
	case window.Tool:
		return strictjson.Object{"tool": key["tool"]}
	case window.Server != "":
		return strictjson.Object{"engine": "server_start"}
	default:
		words, _ := strictjson.Read([]byte(window.Command), strictjson.Bounds{Bytes: 1 << 20, Depth: 64}, nil)
		if command := plan.DeclaredCommand(plan.Object{"commands": liveObject(subject["live"])["commands"]}, liveArray(words)); command != nil {
			words = command["words"]
		}
		return strictjson.Object{"words": words}
	}
}

func registerLiveBasic(masker *livemask.Masker, wire []relaywire.Credential, placed []livemask.Credential) {
	for _, user := range wire {
		if user.PartOf != "" {
			for _, secret := range wire {
				if secret.Env == user.PartOf {
					values := append(append([]string{}, secret.Values...), secret.BadValues...)
					for _, c := range placed {
						if c.Value == secret.Values[0] {
							values = append(values, c.Extra...)
							break
						}
					}
					masker.AddBasic(user.Values[0], values...)
				}
			}
		}
	}
}

func (s *liveCommandSource) applyRelayInputs(facts *observe.LiveFacts, id string) {
	s.mu.Lock()
	facts.Unattributed = facts.Unattributed || s.mcpUnattributed[id]
	s.mu.Unlock()
	inputs := s.store.Inputs()
	facts.RecordingBound = inputs.RecordingBound
	facts.ExchangeBound = inputs.ExchangeBounds[id]
	facts.RelayFault = len(inputs.InvocationFaults[id]) != 0
	for _, fault := range inputs.UnscopedFaults {
		for _, invocation := range fault.Invocations {
			if invocation == id {
				facts.RelayFault = true
			}
		}
	}
}

func liveNeedsCredential(key observe.Key, spec observe.Spec, in observe.LiveInput) bool {
	return (in.Credentials == "supplied" || in.Credentials == "canary") && spec.NeedsCredential && key["family"] != "discovery"
}

func liveCredentialValues(config relaywire.Config, in observe.LiveInput) map[string]string {
	values := map[string]string{}
	for _, c := range config.Credentials {
		if len(c.Values) > 0 {
			values[c.Env] = c.Values[0]
		}
		if c.Secret && (in.Credentials == "canary" || in.Stimulus == "canary_bad_key" || in.Stimulus == "closed_port") {
			delete(values, c.Env)
			if in.Stimulus == "closed_port" {
				if c.ClosedValue != "" {
					values[c.Env] = c.ClosedValue
				}
			} else if len(c.BadValues) > 0 && c.BadValues[0] != "" {
				values[c.Env] = c.BadValues[0]
			}
		} else if in.Stimulus == "canary_bad_key" && len(c.BadValues) > 0 {
			values[c.Env] = c.BadValues[0]
		}
	}
	return values
}

// Validate before opening a window or starting any subject process.
func validateLiveCredentialValues(config relaywire.Config, in observe.LiveInput) error {
	if in.Credentials != "canary" && in.Stimulus != "canary_bad_key" && in.Stimulus != "closed_port" {
		return nil
	}
	values := liveCredentialValues(config, in)
	for _, c := range config.Credentials {
		if c.Secret && values[c.Env] == "" {
			return fmt.Errorf("missing replacement credential for %s", c.Env)
		}
	}
	return nil
}

func livePlaced(config relaywire.Config, key observe.Key, spec observe.Spec, in observe.LiveInput) map[string]string {
	if liveNeedsCredential(key, spec, in) {
		return liveCredentialValues(config, in)
	}
	return map[string]string{}
}

func (s *liveCommandSource) RecordingBound() bool { return s.store.Inputs().RecordingBound }

func (s *liveCommandSource) replayInvocationPolicy(key, preimage strictjson.Object) recording.ReplayInvocation {
	return replayPolicy(key, preimage, strictjson.Object(s.p.Subject), s.replaySet)
}

// closedPortBase reserves and closes a loopback port in both collection modes.
func closedPortBase(basePath, segment string) (string, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	address := listener.Addr().String()
	if err = listener.Close(); err != nil {
		return "", err
	}
	return "http://" + address + strings.TrimRight(basePath, "/") + "/" + segment, nil
}

// enumerationBound allows the exchange bound, declared pacing and relay delivery.
func (s *liveCommandSource) enumerationBound() time.Duration {
	return time.Duration(s.config.Bounds.ExchangeNanoseconds) + time.Duration(s.config.PacingNanoseconds) + 10*time.Second
}

// invokeEnumeration sends one engine page, without retries or redirects.
func (s *liveCommandSource) invokeEnumeration(id, segment string, spec observe.Spec, in observe.LiveInput) (observe.Run, error) {
	request := liveObject(spec.Preimage["engine_request"])
	target := liveString(request["path"])
	pairs := []string{}
	for _, v := range liveArray(request["query"]) {
		p := liveArray(v)
		if len(p) == 2 {
			pairs = append(pairs, url.QueryEscape(liveString(p[0]))+"="+url.QueryEscape(liveString(p[1])))
		}
	}
	headers := map[string][]string{}
	if spec.NeedsCredential {
		values := liveCredentialValues(s.config, in)
		for _, c := range s.config.Credentials {
			if c.PartOf != "" {
				continue
			}
			value := values[c.Env]
			if c.Scheme == "Basic" {
				for _, part := range s.config.Credentials {
					if part.PartOf == c.Env {
						value = base64.StdEncoding.EncodeToString([]byte(values[part.Env] + ":" + value))
						break
					}
				}
			}
			if c.Scheme != "" {
				value = c.Scheme + " " + value
			}
			switch c.Location {
			case "header":
				headers[c.Name] = []string{value}
			case "query":
				kept := pairs[:0]
				for _, pair := range pairs {
					name, _, _ := strings.Cut(pair, "=")
					decoded, err := url.QueryUnescape(name)
					if err != nil || decoded != c.Name {
						kept = append(kept, pair)
					}
				}
				pairs = kept
				pairs = append(pairs, url.QueryEscape(c.Name)+"="+url.QueryEscape(value))
			case "cookie":
				headers["Cookie"] = append(headers["Cookie"], c.Name+"="+value)
			}
		}
	}
	if len(pairs) > 0 {
		target += "?" + strings.Join(pairs, "&")
	}
	raw, err := json.Marshal(map[string]any{"segment": segment, "request": map[string]any{"method": "GET", "target": target, "headers": headers}})
	if err != nil {
		return observe.Run{}, err
	}
	ready := make(chan struct{})
	s.mu.Lock()
	if s.mcpReady == nil {
		s.mcpReady = map[string]chan struct{}{}
	}
	s.mcpReady[id] = ready
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.mcpReady, id); s.mu.Unlock() }()
	if err := s.relay.EngineRequest(relaywire.EngineRequest{ID: id, Request: raw}); err != nil {
		return observe.Run{}, err
	}
	makeContext := s.enumContext
	if makeContext == nil {
		makeContext = func(bound time.Duration) (context.Context, context.CancelFunc) {
			return context.WithTimeout(context.Background(), bound)
		}
	}
	ctx, cancel := makeContext(s.enumerationBound())
	defer cancel()
	select {
	case <-ready:
	case <-s.relay.Faulted():
		return observe.Run{}, s.relay.Err()
	case <-ctx.Done():
		return observe.Run{}, ctx.Err()
	}
	return observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}}}, nil
}

func liveInvocationWords(subject plan.Object, key observe.Key, spec observe.Spec) plan.Array {
	if spec.Preimage["family"] == "sync" {
		words := liveArray(key["words"])
		if key["kind"] == "enumeration" {
			words = liveArray(liveObject(spec.Preimage["parameters"])["command"])
		}
		return liveArray(plan.DeclaredCommand(subject, words)["words"])
	}
	invocation := liveObject(spec.Preimage["invocation"])
	if native, ok := spec.Preimage["invocation"].(map[string]any); ok {
		invocation = strictjson.Object(native)
	}
	return liveArray(invocation["words"])
}

func liveInvocationSubject(key observe.Key) bool { return key["kind"] != "enumeration" }

// requestPolicy carries grade-owned normalization inputs with the raw facts.
func (s *liveCommandSource) requestPolicy(f *observe.LiveFacts) {
	for _, v := range s.mcpValues {
		f.PerGrade = append(f.PerGrade, v)
	}
	for _, v := range s.cliValues {
		f.PerGrade = append(f.PerGrade, v)
	}
	for _, v := range s.replayValues {
		f.PerGrade = append(f.PerGrade, v)
	}
	if s.replaySet != nil {
		for _, v := range liveArray(s.replaySet.Facts["per_grade"]) {
			if value := liveString(liveObject(v)["value"]); value != "" {
				f.PerGrade = append(f.PerGrade, value)
			}
		}
	}
	if s.replay != nil {
		f.RequestMasker = s.replay.RequestTextPolicy()
	}
	sort.Strings(f.PerGrade)
}

func (s *liveCommandSource) steeringReports(segment string) ([]relaywire.Exchange, []relaywire.Refusal, []bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	exchanges := []relaywire.Exchange{}
	refusals := []relaywire.Refusal{}
	order := []bool{}
	xi, ri := 0, 0
	for _, refused := range s.steeringReportOrder {
		if refused {
			r := s.steeringRefusals[ri]
			ri++
			var v struct{ Invocation string }
			if json.Unmarshal(r.Record, &v) == nil && strings.HasPrefix(v.Invocation, "trial:"+segment) {
				refusals = append(refusals, r)
				order = append(order, true)
			}
		} else {
			x := s.steeringExchanges[xi]
			xi++
			if strings.HasPrefix(x.Invocation, "trial:"+segment) {
				exchanges = append(exchanges, x)
				order = append(order, false)
			}
		}
	}
	return exchanges, refusals, order
}

// CloseConformance fixes conformance captures while retaining the trial relay.
func (s *liveCommandSource) CloseConformance() error {
	if !s.mixed {
		return s.close()
	}
	s.conformanceOnce.Do(func() {
		if err := s.CloseMCP(); err != nil {
			s.conformanceError = err
			return
		}
		ctx, cancel := contextWithRelayBound()
		defer cancel()
		err := s.relay.Checkpoint(ctx)
		s.conformanceError = s.finishStore(err)
	})
	return s.conformanceError
}

func (s *liveCommandSource) watchSteeringReports(segment string, observer func([]relaywire.Exchange, []relaywire.Refusal)) func() {
	var mu sync.Mutex
	active := true
	wrapped := func(xs []relaywire.Exchange, rs []relaywire.Refusal) {
		mu.Lock()
		defer mu.Unlock()
		if active {
			observer(xs, rs)
		}
	}
	s.mu.Lock()
	s.steeringReportObserver = wrapped
	s.steeringObserverSegment = segment
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		s.steeringReportObserver = nil
		s.steeringObserverSegment = ""
		s.mu.Unlock()
		// Wait for an observation already dispatched before discarding the scanner.
		mu.Lock()
		active = false
		mu.Unlock()
	}
}

func (s *liveCommandSource) steeringReportBarrier(ctx context.Context, segment string) error {
	ack := "reports:" + segment
	ready := make(chan struct{})
	s.mu.Lock()
	if s.mcpReady == nil {
		s.mcpReady = map[string]chan struct{}{}
	}
	s.mcpReady[ack] = ready
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.mcpReady, ack); s.mu.Unlock() }()
	raw, err := json.Marshal(map[string]any{"segment": segment, "request": map[string]string{"method": "PQL_REPORT_BARRIER"}})
	if err != nil {
		return err
	}
	if err = s.relay.EngineRequest(relaywire.EngineRequest{ID: ack, Request: raw}); err != nil {
		return err
	}
	select {
	case <-ready:
		return nil
	case <-s.relay.Faulted():
		return s.relay.Err()
	case <-ctx.Done():
		return ctx.Err()
	}
}
