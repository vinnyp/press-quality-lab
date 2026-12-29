package store

import (
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

type object = strictjson.Object
type array = strictjson.Array

const MaxInteger int64 = 9007199254740991

// BaselineByteLimit is a practical, generous bound for real histories, not a
// specification limit: 2048 * 64 KiB plus a 16 MiB envelope. QS11 bounds a
// literal's canonical form; stored literals retain their original spelling,
// and rulebook §12 carries out-of-scope entries forward.
const BaselineByteLimit = 2048*(64<<10) + (16 << 20)

var approvedNamePattern = regexp.MustCompile(`^rules-[1-9][0-9]*$`)

var hashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
var datePattern = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$`)

// Integer enforces the judge contract's nonnegative, exact integer spelling.
func Integer(v any) (int64, bool) {
	n, ok := v.(strictjson.Number)
	if !ok || strings.ContainsAny(string(n), ".eE") {
		return 0, false
	}
	x, err := strconv.ParseInt(string(n), 10, 64)
	return x, err == nil && x >= 0 && x <= MaxInteger
}

type shape struct {
	contract       bool
	unboundedBelow bool
	kind           string
	fields         map[string]*shape
	item           *shape
	choices        []*shape
	values         []string
	nullable       bool
	min, max       int
	pattern        *regexp.Regexp
	minimum        int64
}

func str() *shape                       { return &shape{kind: "string", max: -1} }
func enum(values string) *shape         { s := str(); s.values = strings.Fields(values); return s }
func integer(min int64) *shape          { return &shape{kind: "integer", minimum: min, max: -1} }
func null(s *shape) *shape              { c := *s; c.nullable = true; return &c }
func fields(f map[string]*shape) *shape { return &shape{kind: "object", fields: f} }
func list(s *shape) *shape              { return &shape{kind: "array", item: s, max: -1} }
func dictionary(s *shape) *shape        { return &shape{kind: "object", item: s} }
func anyOf(s ...*shape) *shape          { return &shape{choices: s} }
func hash() *shape                      { s := str(); s.pattern = hashPattern; return s }
func placeholder() *shape {
	s := str()
	s.min = 1
	s.max = 4096
	return fields(map[string]*shape{"placeholder": s})
}
func (s *shape) valid(v any) bool {
	if v == nil && s.nullable {
		return true
	}
	if len(s.choices) > 0 {
		for _, c := range s.choices {
			if c.valid(v) {
				return true
			}
		}
		return false
	}
	switch s.kind {
	case "true":
		return v == true
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "any":
		return true
	case "string":
		x, ok := v.(string)
		if !ok {
			return false
		}
		n := utf8.RuneCountInString(x)
		if n < s.min || s.max >= 0 && n > s.max || s.pattern != nil && !s.pattern.MatchString(x) {
			return false
		}
		if s.values != nil {
			for _, w := range s.values {
				if w == x {
					return true
				}
			}
			return false
		}
		return true
	case "integer":
		if s.contract {
			n, ok := Integer(v)
			return ok && n >= s.minimum
		}
		raw, ok := v.(strictjson.Number)
		if !ok {
			return false
		}
		n, ok := new(big.Rat).SetString(string(raw))
		if !ok || !n.IsInt() {
			return false
		}
		if !s.unboundedBelow && n.Cmp(new(big.Rat).SetInt64(s.minimum)) < 0 {
			return false
		}
		return s.max < 0 || n.Cmp(new(big.Rat).SetInt64(int64(s.max))) <= 0
	case "array":
		a, ok := v.(array)
		if !ok || len(a) < s.min || s.max >= 0 && len(a) > s.max {
			return false
		}
		for _, x := range a {
			if !s.item.valid(x) {
				return false
			}
		}
		return true
	case "object":
		o, ok := v.(object)
		if !ok || s.max > 0 && len(o) > s.max {
			return false
		}
		if s.fields != nil {
			if len(o) != len(s.fields) {
				return false
			}
			for k, c := range s.fields {
				x, ok := o[k]
				if !ok || !c.valid(x) {
					return false
				}
			}
			return true
		}
		for k, x := range o {
			if s.pattern != nil && !s.pattern.MatchString(k) || !s.item.valid(x) {
				return false
			}
		}
		return true
	}
	return false
}
func computation(precondition bool) *shape {
	captures := list(str())
	if precondition {
		captures.max = 0
	}
	return fields(map[string]*shape{"argv": list(str()), "budget_seconds": integer(1), "captures": captures, "files": dictionary(hash())})
}
func parameterShapes() []*shape {
	return []*shape{
		fields(map[string]*shape{}),
		fields(map[string]*shape{"declared_count": anyOf(integer(0), placeholder()), "commands": list(list(str()))}),
		fields(map[string]*shape{"exit_codes": null(list(&shape{kind: "integer", minimum: 0, max: 255}))}),
		fields(map[string]*shape{"bound": integer(1)}),
		fields(map[string]*shape{"path": str(), "kind": enum("credential seeded_state"), "text_sha256": hash(), "commands": list(fields(map[string]*shape{"words": list(str()), "offline_args": list(str()), "env": dictionary(hash()), "budget_seconds": integer(1)}))}),
		fields(map[string]*shape{"secret": placeholder()}),
	}
}
func preimageShape() *shape {
	ps := parameterShapes()
	source := fields(map[string]*shape{"computation": computation(true)})
	expected := null(anyOf(fields(map[string]*shape{"literal": {kind: "any"}, "precondition": null(source)}), fields(map[string]*shape{"computation": computation(false), "precondition": {nullable: true}})))
	return fields(map[string]*shape{
		"scheme": enum("pql-check-id-1"), "probe": null(enum("discovery bare byte_bound exit_codes planted_secret store_unchanged")),
		"runbook": null(str()), "step": null(str()), "index": null(integer(0)), "earlier": list(hash()), "dimension": str(), "predicate": null(str()), "path": null(str()), "words": null(list(str())), "offline_args": list(str()), "env": dictionary(hash()), "budget_seconds": null(&shape{kind: "integer", max: -1, unboundedBelow: true}), "seed": anyOf(null(hash()), placeholder()), "store": anyOf(null(str()), placeholder()), "bookkeeping": list(str()), "parameters": anyOf(ps...), "expected": expected,
	})
}
func validParameters(p object) bool {
	ps := parameterShapes()
	v := p["parameters"]
	switch p["probe"] {
	case "discovery":
		return ps[1].valid(v)
	case "bare", nil:
		return ps[2].valid(v)
	case "byte_bound":
		if p["words"] == nil {
			return ps[0].valid(v)
		}
		return ps[3].valid(v)
	case "exit_codes":
		if p["words"] == nil {
			return ps[0].valid(v)
		}
		return ps[2].valid(v) && obj(v)["exit_codes"] != nil
	case "planted_secret":
		return ps[0].valid(v) || ps[4].valid(v) || ps[5].valid(v)
	case "store_unchanged":
		return ps[0].valid(v)
	}
	return false
}
func obj(v any) object {
	o, ok := v.(object)
	if !ok {
		return nil
	}
	return o
}

var baselineShape = newBaselineShape()
var baseline11Shape = newBaseline11Shape()
var baseline12Shape = newBaseline12Shape()
var baseline14Shape = newBaseline14Shape()
var baseline15Shape = newBaseline15Shape()

func newBaseline11Shape() *shape {
	s := newBaselineShape()
	s.fields["baseline_version"] = enum("1.1")
	s.fields["spec_version"] = enum("1.1")
	short := str()
	short.max = 32
	commit := str()
	commit.pattern = regexp.MustCompile(`^[0-9a-f]{40}$`)
	build := str()
	build.pattern = regexp.MustCompile(`^[0-9A-Za-z]{1,32}$`)
	promotions := list(fields(map[string]*shape{"evidence_sha256": hash(), "tested_commit": commit, "build": build, "arch": enum("arm64")}))
	promotions.max = 64
	entry := fields(map[string]*shape{"standing": enum("named flagged"), "os_version": null(short), "os_build": null(short), "arch": null(short), "promotions": promotions})
	standings := dictionary(anyOf(enum("made_under_1_0"), entry))
	standings.pattern = hashPattern
	s.fields["standings"] = standings
	return s
}

func newBaselineShape() *shape {
	version := str()
	version.max = 32
	path := str()
	path.min = 1
	path.max = 4096
	date := str()
	date.pattern = datePattern
	entry := fields(map[string]*shape{"check_id": str(), "kind": enum("plain prompt comparison"), "dimension": enum("availability execution graceful-failure robustness response-correctness determinism cli-mcp-parity provenance-honesty completeness-signaling output-conformance flag-conformance bounding discoverability error-message-quality token-economy side-effect-integrity idempotency destructive-guard pii-secret-hygiene steering tool-description-efficacy"), "result": enum("held failed"), "rulebook_version": str(), "tier": enum("offline live replay scripted mixed"), "condition": null(str()), "k": null(&shape{kind: "integer", contract: true}), "n": null(&shape{kind: "integer", contract: true})})
	preimages := dictionary(preimageShape())
	preimages.pattern = hashPattern
	return fields(map[string]*shape{"baseline_version": enum("1.0"), "spec_version": enum("1.0"), "rulebook_version": version, "subject_file_digest": hash(), "subject_file_path": path, "created_at": date, "baseline": fields(map[string]*shape{"entries": list(entry)}), "preimages": preimages})
}

// ParseBaseline checks the schema and integer spelling. X11's relational checks belong
// to the judge for named files, and to the store reader for stored files.
func ParseBaseline(data []byte) (strictjson.Object, string) {
	v, ok := strictjson.Read(data, strictjson.Bounds{Bytes: BaselineByteLimit, Depth: 64, NumberChars: 4096, ExponentDigits: 4}, nil)
	o, objectOK := v.(object)
	if !ok || !objectOK {
		return nil, "QE4"
	}
	schema := baselineShape
	if o["baseline_version"] == "1.1" {
		schema = baseline11Shape
	}
	if o["baseline_version"] == "1.2" || o["baseline_version"] == "1.3" {
		schema = baseline12Shape
	}
	if o["baseline_version"] == "1.4" {
		schema = baseline14Shape
	}
	if o["baseline_version"] == "1.5" {
		schema = baseline15Shape
	}
	if o["baseline_version"] == "2.0" {
		schema = newBaseline20Shape(o["lane"] == "offline")
	}
	if !schema.valid(o) || o["baseline_version"] != o["spec_version"] {
		if schema.invalidPlaceholder(o) {
			return nil, "QS5"
		}
		if _, present := o["preimages"]; present {
			preimages := dictionary(preimageShape())
			if o["baseline_version"] == "1.4" {
				preimages = dictionary(preimage14Shape())
			}
			if o["baseline_version"] == "1.5" || o["baseline_version"] == "2.0" {
				preimages = dictionary(preimage15Shape())
			}
			preimages.pattern = hashPattern
			if !preimages.valid(o["preimages"]) {
				return nil, "QE2"
			}
		}
		return nil, "QE4"
	}
	if (o["baseline_version"] == "1.1" || o["baseline_version"] == "1.2" || o["baseline_version"] == "1.3" || o["baseline_version"] == "1.4" || (o["baseline_version"] == "1.5" || o["baseline_version"] == "2.0" && o["lane"] != "offline")) && !validStandings(o) {
		return nil, "QE4"
	}
	if (o["baseline_version"] == "1.2" || o["baseline_version"] == "1.3" || o["baseline_version"] == "1.4" || o["baseline_version"] == "1.5" || o["baseline_version"] == "2.0") && !validLane(o) {
		return nil, "QE4"
	}
	for _, v := range obj(o["preimages"]) {
		valid := validParameters(obj(v))
		if o["baseline_version"] == "1.4" {
			valid = validParameters14(obj(v))
		}
		if o["baseline_version"] == "1.5" || o["baseline_version"] == "2.0" {
			valid = validParameters15(obj(v))
		}
		if !valid {
			if preimageShape().invalidPlaceholder(v) {
				return nil, "QS5"
			}
			return nil, "QE2"
		}
	}
	return o, ""
}
func (s *shape) invalidPlaceholder(v any) bool {
	if s.valid(v) {
		return false
	}
	if o, ok := v.(object); ok {
		if _, found := o["placeholder"]; found {
			return true
		}
		for k, child := range o {
			sub := s.item
			if s.fields != nil {
				sub = s.fields[k]
			}
			if sub != nil && sub.invalidPlaceholder(child) {
				return true
			}
		}
	}
	if a, ok := v.(array); ok && s.item != nil {
		for _, child := range a {
			if s.item.invalidPlaceholder(child) {
				return true
			}
		}
	}
	for _, choice := range s.choices {
		if choice.invalidPlaceholder(v) {
			return true
		}
	}
	return false
}

// StoredEntriesValid checks exactly X11's baseline-only relationships.
func StoredEntriesValid(doc object) bool {
	entries, ok := obj(doc["baseline"])["entries"].(array)
	if !ok {
		return false
	}
	seen := map[string]bool{}
	var sum int64
	for _, v := range entries {
		e := obj(v)
		id, ok := e["check_id"].(string)
		if !ok {
			return false
		}
		if seen[id] {
			return false
		}
		seen[id] = true
		if e["kind"] != "prompt" {
			continue
		}
		_, condition := e["condition"].(string)
		k, kok := Integer(e["k"])
		n, nok := Integer(e["n"])
		if !condition || !kok || !nok || n == 0 || k > n || sum > MaxInteger-n {
			return false
		}
		sum += n
	}
	return true
}

// validStandings enforces QR5's exact key set and promotion cardinality.
func validStandings(doc object) bool {
	standings := obj(doc["standings"])
	ids := map[string]bool{}
	entries, ok := obj(doc["baseline"])["entries"].(array)
	if !ok {
		return false
	}
	for _, v := range entries {
		id, ok := obj(v)["check_id"].(string)
		if !ok {
			return false
		}
		ids[id] = true
	}
	if len(ids) != len(standings) || len(standings) > 100000 {
		return false
	}
	for id, v := range standings {
		if !ids[id] {
			return false
		}
		if v == "made_under_1_0" {
			continue
		}
		e := obj(v)
		if e["standing"] == "none" {
			continue
		}
		promotions, ok := e["promotions"].(array)
		if !ok {
			return false
		}
		if e["standing"] == "named" && len(promotions) == 0 || e["standing"] == "flagged" && len(promotions) != 0 {
			return false
		}
	}
	return true
}

// LivePreimageValid validates live check and steering prompt preimages.
// Offline preimages retain preimageShape and its original scheme.
// Family parameter semantics are fixed by placement, not by this envelope.
func LivePreimageValid(v object) bool {
	if v["scheme"] == "pql-steering-prompt-1" {
		name := str()
		name.min, name.max = 1, 64
		name.pattern = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
		return fields(map[string]*shape{"scheme": enum("pql-steering-prompt-1"), "prompt": name}).valid(v)
	}
	plain := preimageShape()
	f := map[string]*shape{}
	for k, s := range plain.fields {
		f[k] = s
	}
	delete(f, "words")
	delete(f, "offline_args")
	f["scheme"] = enum("pql-check-id-live-1")
	f["family"] = null(enum("discovery bare byte_bound exit_codes store_unchanged determinism source_label error_path mcp sync key_leak exclusion"))
	f["probe"] = null(enum("remote store key_unset canary_bad_key injected_429 injected_5xx closed_port start listing call invalid recovers bounding forced_budget run list search nonsense count completeness enumeration hints gap"))
	arguments := dictionary(&shape{kind: "any"})
	pair := list(arguments)
	pair.min = 2
	pair.max = 2
	f["invocation"] = null(anyOf(fields(map[string]*shape{"words": list(str()), "args": list(str())}), fields(map[string]*shape{"tool": str(), "arguments": anyOf(arguments, pair)})))
	f["origin"] = str()
	f["base_path"] = str()
	pointer := str()
	pointer.max = 1024
	pointer.pattern = regexp.MustCompile(`^(/([^/~]|~[01])*)*$`)
	pathIndex := integer(0)
	pathIndex.max = 255
	query := str()
	query.min = 1
	query.max = 256
	requestPart := anyOf(fields(map[string]*shape{"query": query}), fields(map[string]*shape{"body": pointer}), fields(map[string]*shape{"path": pathIndex}))
	pattern := str()
	pattern.max = 256
	pattern.min = 1
	outputPart := anyOf(fields(map[string]*shape{"pointer": pointer}), fields(map[string]*shape{"pattern": pattern}))
	volatile := list(fields(map[string]*shape{"invocation": anyOf(fields(map[string]*shape{"words": list(str())}), fields(map[string]*shape{"tool": str()})), "request": list(requestPart), "response": list(pointer), "output": list(outputPart)}))
	volatile.max = 1024
	f["volatile"] = volatile
	f["parameters"] = dictionary(&shape{kind: "any"})
	pre := computation(true)
	pre.fields["reads"] = list(str())
	source := fields(map[string]*shape{"computation": pre})
	noReads := list(str())
	noReads.max = 0
	f["expected"] = null(anyOf(fields(map[string]*shape{"literal": {kind: "any"}, "precondition": null(source), "reads": noReads}), fields(map[string]*shape{"computation": computation(false), "precondition": {nullable: true}, "reads": list(str())})))
	if !fields(f).valid(v) || len(obj(v["parameters"])) > 256 {
		return false
	}
	inv := obj(v["invocation"])
	if args, ok := inv["arguments"].(object); ok && len(args) > 256 {
		return false
	}
	for _, a := range func() array {
		a, ok := inv["arguments"].(array)
		if !ok {
			return nil
		}
		return a
	}() {
		if len(obj(a)) > 256 {
			return false
		}
	}
	return true
}

func newBaseline12Shape() *shape {
	s := newBaseline11Shape()
	s.fields["baseline_version"], s.fields["spec_version"] = enum("1.2 1.3"), enum("1.2 1.3")
	lane := str()
	lane.pattern = regexp.MustCompile(`^(offline|live|replay/[0-9a-f]{64})$`)
	s.fields["lane"] = lane
	s.fields["live_preimages"] = dictionary(&shape{kind: "any"})
	none := fields(map[string]*shape{"standing": enum("none"), "grade_id": null(str()), "recording_digest": null(hash())})
	none.fields["grade_id"].pattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
	standings := s.fields["standings"]
	standings.item = anyOf(standings.item, none)
	return s
}

func validLane(doc object) bool {
	lane := stringField(doc["lane"])
	live := obj(doc["live_preimages"])
	for id, v := range live {
		if !hashPattern.MatchString(id) || !LivePreimageValid(obj(v)) {
			return false
		}
	}
	if lane == "offline" {
		if len(live) != 0 {
			return false
		}
		for _, v := range obj(doc["standings"]) {
			if obj(v)["standing"] == "none" {
				return false
			}
		}
		return true
	}
	if len(obj(doc["preimages"])) != 0 {
		return false
	}
	tier := "live"
	if strings.HasPrefix(lane, "replay/") {
		tier = "replay"
	}
	entries, ok := obj(doc["baseline"])["entries"].(array)
	if !ok {
		return false
	}
	for _, v := range entries {
		e := obj(v)
		standing := obj(obj(doc["standings"])[stringField(e["check_id"])])
		prompt := tier == "live" && e["kind"] == "prompt"
		if (e["kind"] != "plain" && !prompt) || e["tier"] != tier || standing["standing"] != "none" {
			return false
		}
		if tier == "replay" && (standing["grade_id"] != nil || standing["recording_digest"] != nil) {
			return false
		}
		if tier == "live" && standing["grade_id"] == nil {
			return false
		}
	}
	return true
}
