package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"os"
	"strings"
	"sync"

	"github.com/vinnyp/press-quality-lab/internal/credentialtext"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

type shapePlace struct {
	digest [32]byte
	place  string
}
type keyLeakCollector struct {
	homeValues   map[string]map[string]bool
	publicShapes map[[32]byte]bool
	captured     map[[32]byte]bool
	subjects     map[string]bool
	mu           sync.Mutex
	scanner      *livemask.Masker
	facts        observe.KeyLeakFacts
	shapes       []shapePlace
	supplied     map[[32]byte]bool
}

func newKeyLeakCollector(config relaywire.Config, scanner *livemask.Masker) *keyLeakCollector {
	c := &keyLeakCollector{publicShapes: map[[32]byte]bool{}, scanner: scanner, supplied: map[[32]byte]bool{}, subjects: map[string]bool{}, captured: map[[32]byte]bool{}}
	for _, v := range config.Credentials {
		if !v.Secret {
			for _, value := range v.Values {
				for _, shape := range livemask.ShapeValues(value) {
					c.publicShapes[sha256.Sum256([]byte(shape))] = true
				}
			}
		}
		if v.Secret {
			c.facts.SecretEnvs = append(c.facts.SecretEnvs, v.Env)
			if len(v.Values) > 0 && len(v.Values[0]) < 8 {
				c.facts.Short = append(c.facts.Short, v.Env)
			}
		}
	}
	return c
}
func (c *keyLeakCollector) text(place string, b []byte, cut, shape bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	const bound = 1 << 20
	if len(b) > bound {
		cut = true
		b = b[:bound]
	}
	c.facts.ScanBound = c.facts.ScanBound || cut
	if cut {
		c.facts.ScanDetails = append(c.facts.ScanDetails, place+": kept stream or result byte bound reached")
	}
	c.value(place, b)
	if shape {
		for _, v := range livemask.ShapeValues(string(b)) {
			if c.publicShapes[sha256.Sum256([]byte(v))] {
				continue
			}
			c.shapes = append(c.shapes, shapePlace{sha256.Sum256([]byte(v)), place})
		}
	}
}

// value runs under mu; file bounds are applied by ScanLiveHome, not QE10.
func (c *keyLeakCollector) value(place string, b []byte) {
	if c.scanner != nil && c.scanner.ScanValuesOutsideText(string(b), nil) {
		c.facts.Found = true
		c.facts.Leaks = append(c.facts.Leaks, observe.Leak{Place: place, Encoding: "QL23"})
	}
}
func (c *keyLeakCollector) response(text string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	// QL47 reads supplied shapes in every QL23 normalized text. Readings
	// stops when escape resolution changes nothing; equal texts scan once.
	seen := map[string]bool{}
	for reading := range credentialtext.Readings(text) {
		if seen[reading.Text] {
			continue
		}
		seen[reading.Text] = true
		for _, v := range livemask.ShapeValues(reading.Text) {
			c.supplied[sha256.Sum256([]byte(v))] = true
		}
	}
}

func (c *keyLeakCollector) home(home string, l strictjson.Object, store string, placed map[string]string, config relaywire.Config, workspace ...*throwaway.Workspace) {
	if home == "" {
		return
	}
	keyFile := liveString(liveObject(l["key_file"])["path"])
	c.mu.Lock()
	defer c.mu.Unlock()
	c.facts.KeyFile = keyFile
	if c.homeValues == nil {
		c.homeValues = map[string]map[string]bool{}
	}
	if c.homeValues[home] == nil {
		c.homeValues[home] = map[string]bool{}
	}
	for _, credential := range config.Credentials {
		if v, ok := placed[credential.Env]; credential.Secret && ok {
			c.homeValues[home][v] = true
		}
	}

	result, e := throwaway.ScanLiveHome(home, throwaway.LiveScanOptions{Store: store, StoreMax: int64(liveNumber(l["store_max_bytes"])), Entry: func(n string, info os.FileInfo) {
		invalid := n == keyFile && (!info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0)
		invalid = invalid || keyFile != "" && strings.HasPrefix(keyFile, n+"/") && info.Mode()&os.ModeSymlink != 0
		if invalid {
			c.facts.Found = true
			c.facts.Leaks = append(c.facts.Leaks, observe.Leak{Place: "home/" + n, Encoding: "key_file"})
		}
	}, Visit: func(n string, b []byte, _ uint32) {
		if n != keyFile {
			c.value("home/"+n, b)
			return
		}
		valid := false
		for v := range c.homeValues[home] {
			valid = valid || bytes.Equal(b, []byte(v)) || bytes.Equal(b, []byte(v+"\n"))
		}
		if !valid {
			c.facts.Found = true
			c.facts.Leaks = append(c.facts.Leaks, observe.Leak{Place: "home/" + n, Encoding: "key_file"})
		}
	}}, workspace...)
	c.facts.ScanBound = c.facts.ScanBound || e != nil || result.BoundReached || result.Unreadable
	c.facts.ScanDetails = append(c.facts.ScanDetails, result.LiveDetails...)
	if e != nil {
		c.facts.ScanDetails = append(c.facts.ScanDetails, "home scan could not finish")
	}
}
func (c *keyLeakCollector) exchange(f *relaywire.Exchange, config relaywire.Config) {
	if f.Invocation == "identity" {
		return
	}
	var response struct {
		Body    []byte
		Headers map[string][]string
		Status  int
	}
	var attribution struct{ Credentials []struct{ Env, State string } }
	if json.Unmarshal(f.Response, &response) != nil || json.Unmarshal(f.Attribution, &attribution) != nil {
		c.mu.Lock()
		c.facts.ScanBound = true
		c.facts.ScanDetails = append(c.facts.ScanDetails, "request or response frame could not be read")
		c.mu.Unlock()
		return
	}
	// Credential parts do not supply an exemption for a shape found in output.
	body := string(response.Body)
	locations, e := livemask.ResponseLocationSpans(body, config.ResponseBodies)
	if e == nil {
		for i := len(locations) - 1; i >= 0; i-- {
			loc := locations[i]
			if loc.Start >= 0 && loc.End <= len(body) {
				body = body[:loc.Start] + strings.Repeat(" ", loc.End-loc.Start) + body[loc.End:]
			}
		}
		c.response(body)
	}
	for n, vs := range response.Headers {
		declared := false
		for _, h := range config.ResponseHeaders {
			declared = declared || strings.EqualFold(n, h)
		}
		c.response(n)
		if !declared {
			for _, v := range vs {
				c.response(v)
			}
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.subjects[f.Invocation] {
		return
	}
	for _, state := range attribution.Credentials {
		c.facts.Reads = append(c.facts.Reads, observe.KeyRead{Env: state.Env, State: state.State, Class: f.Class, Status: response.Status})
	}
}
func (c *keyLeakCollector) result() observe.KeyLeakFacts {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := c.facts
	out.Leaks = append([]observe.Leak(nil), out.Leaks...)
	out.ScanDetails = append([]string(nil), out.ScanDetails...)
	seen := map[shapePlace]bool{}
	for _, s := range c.shapes {
		if seen[s] {
			continue
		}
		seen[s] = true
		leak := observe.Leak{Place: s.place, Encoding: "known_shape"}
		if c.supplied[s.digest] {
			out.ExemptShapes = append(out.ExemptShapes, leak)
		} else {
			out.Found = true
			out.Leaks = append(out.Leaks, leak)
		}
	}
	return out
}

// KeyLeakEvidence drains the final relay requests before the grade-wide probe
// is resolved. Closing is idempotent for the grade's later cleanup checkpoint.
func (s *liveCommandSource) KeyLeakEvidence() (observe.KeyLeakFacts, error) {
	err := s.CloseConformance()
	if s.keyLeaks == nil {
		return observe.KeyLeakFacts{}, err
	}
	out := s.keyLeaks.result()
	out.Found = out.Found || s.final.RequestLeak
	if s.final.RequestLeak {
		out.Leaks = append(out.Leaks, observe.Leak{Place: "request", Encoding: "QL23"})
	}
	out.ScanBound = out.ScanBound || s.final.ScanBound
	if s.final.ScanBound {
		out.ScanDetails = append(out.ScanDetails, "subject request could not be read in full")
	}
	out.RelayFault = s.final.Inputs.AnyRelayFault || s.final.Inputs.RelayFault
	out.RecordingBound = s.final.Inputs.RecordingBound || s.final.Inputs.LearnedBound
	if err != nil && !s.final.Inputs.LearnedBound {
		out.RelayFault = true
	}
	return out, nil
}

func (c *keyLeakCollector) subject(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.subjects[id] = true
}

// CaptureKeyLeakInvocation is shared by CLI and MCP sources. CLI calls it
// before snapshotting can repair permissions; the collection adapter calls it
// for any invocation returned by a surface-specific source. Repeated calls for
// the same key do not rescan a home after its mode snapshot. MCP homes wait
// for session teardown, including the tool calls that share the home.
func (s *liveCommandSource) CaptureKeyLeakInvocation(key observe.Key, spec observe.Spec, in observe.LiveInput, run observe.Run) {
	if s.keyLeaks == nil || run.CopyChanged {
		return
	}
	sum := sha256.Sum256(strictjson.Write(strictjson.Object(key)))
	s.keyLeaks.mu.Lock()
	if s.keyLeaks.captured[sum] {
		s.keyLeaks.mu.Unlock()
		return
	}
	s.keyLeaks.captured[sum] = true
	s.keyLeaks.mu.Unlock()
	s.keyLeaks.text("stdout", run.Stdout, run.StdoutCut, true)
	s.keyLeaks.text("stderr", run.Stderr, run.StderrCut, true)
	if run.Live != nil {
		for _, text := range run.Live.LeakTexts {
			s.keyLeaks.text(text.Place, text.Bytes, text.Cut, true)
		}
	}
	scan := func() {
		s.keyLeaks.home(spec.HomePath, liveObject(s.p.Subject["live"]), liveString(s.p.Subject["store"]), livePlaced(s.config, key, spec, in), s.config, s.process.Workspace)
	}
	if key["kind"] == "server_start" || key["kind"] == "tool_call" {
		start := key
		if key["kind"] == "tool_call" {
			start = liveObject(key["start"])
		}
		if session := s.mcpSessions[mcpID(start)]; session != nil {
			if session.homeScan == nil {
				session.homeScan = scan
			}
			if session.client == nil {
				s.scanMCPHome(session)
			}
			return
		}
	}
	scan()
}
