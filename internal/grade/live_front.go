package grade

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func unfilled(v any) bool {
	m, ok := v.(strictjson.Object)
	_, placeholder := m["placeholder"]
	return v == nil || ok && placeholder
}

// liveDeclarations reads credentials once, in declaration order, before any plan
// is stated. Only names and causes can escape this function on refusal.
func liveDeclarations(o Options, s subject.File, masker *record.Masker) ([]store.Binding, error) {
	return liveDeclarationsWithCredentials(o, s, masker, nil, nil)
}

func liveDeclarationsWithCredentials(o Options, s subject.File, masker *record.Masker, checkAgent, checkClaude func() error) ([]store.Binding, error) {
	refuse := func(rule, cause string) ([]store.Binding, error) { return nil, failure(2, rule, cause) }
	l := subjectObject(s["live"])
	if !subject.VersionAtLeast(s["subject_file_version"], "1.1") || s["live"] == nil {
		return refuse("QL9", "live_declarations_missing")
	}
	for _, name := range []string{"base_url", "origin", "base_path"} {
		if unfilled(l[name]) {
			return refuse("QL10", "live_declarations_missing")
		}
	}
	credentials := subjectArray(l["credentials"])
	for _, v := range credentials {
		if c := subjectObject(v); c["form"] != nil && unfilled(c["form"]) {
			return refuse("QL11", "live_declarations_missing")
		}
	}
	if o.Mode == plan.ReplayMode {
		var environment []string
		for _, value := range subjectObject(l["env"]) {
			environment = append(environment, stringValue(value))
		}
		masker.SetLive(livemask.NewSupplied(nil, environment))
		return nil, nil
	}
	if unfilled(s["binary"]) || unfilled(l["cost_unit"]) {
		return refuse("QL26", "live_declarations_missing")
	}
	for _, v := range credentials {
		if unfilled(subjectObject(v)["env"]) {
			return refuse("QL26", "live_declarations_missing")
		}
	}
	entries := append(strictjson.Array{}, subjectArray(l["commands"])...)
	entries = append(entries, subjectArray(subjectObject(l["mcp"])["tools"])...)
	for _, v := range entries {
		c := subjectObject(v)
		if _, ok := c["calls"].(strictjson.Object); ok {
			if _, placeholder := subjectObject(c["calls"])["placeholder"]; placeholder {
				return refuse("QL26", "live_declarations_missing")
			}
		}
		_, pricePresent := c["cost_per_call"]
		_, excluded := c["must_not_run"]
		if unfilled(c["cost_per_call"]) && (pricePresent || !excluded) {
			return refuse("QL26", "live_declarations_missing")
		}
	}
	if slices.Contains(o.Scope, "steering") {
		if s["subject_file_version"] == "1.1" || s["steering"] == nil || l["mcp"] == "none" || unfilled(l["mcp"]) {
			return refuse("QL9", "steering_declarations_missing")
		}
		if _, err := plan.SteeringPrice(stringValue(subjectObject(s["steering"])["model"])); err != nil {
			return refuse("LS37", "model_unpriced")
		}
	}
	if checkAgent != nil {
		if err := checkAgent(); err != nil {
			return nil, err
		}
	}
	bindings := []store.Binding{}
	var maskedCredentials []livemask.Credential
	var environment []string
	for _, v := range credentials {
		c := subjectObject(v)
		name := stringValue(c["env"])
		value := os.Getenv(name)
		bindings = append(bindings, store.Binding{Env: name, Value: value})
		form := subjectObject(c["form"])
		maskedCredentials = append(maskedCredentials, livemask.Credential{Value: value, Secret: c["secret"] == true, Prefix: stringValue(form["prefix"]), Alphabet: stringValue(form["alphabet"])})
	}
	for _, value := range subjectObject(l["env"]) {
		environment = append(environment, stringValue(value))
	}
	masker.SetLive(livemask.NewSupplied(maskedCredentials, environment))
	for i, v := range credentials {
		c := subjectObject(v)
		part := stringValue(c["part_of"])
		if part != "" {
			for j, b := range bindings {
				if b.Env == part {
					masker.Live().AddBasic(bindings[i].Value, bindings[j].Value)
				}
			}
		}
	}

	if !o.PlanOnly {
		for _, b := range bindings {
			if b.Value == "" {
				return refuse("QL11", "key_missing")
			}
		}
	}
	if checkClaude != nil {
		if err := checkClaude(); err != nil {
			return nil, err
		}
	}
	for i, b := range bindings {
		c := subjectObject(credentials[i])
		if b.Value != "" && c["secret"] == true && !credentialMatches(b.Value, subjectObject(c["form"])) {
			return refuse("QL11", "credential_form_mismatch")
		}
	}
	if strings.HasPrefix(stringValue(l["origin"]), "http:") {
		for _, b := range bindings {
			if b.Value != "" && !strings.HasPrefix(b.Value, "pql-synthetic-") {
				return refuse("QL10", "identity_check")
			}
		}
	}
	return bindings, nil
}

// readClaudeCredential keeps LS44's credential separate from live.credentials.
func readClaudeCredential(o Options, s subject.File) (store.Binding, error) {
	if o.Mode != plan.LiveMode || !slices.Contains(o.Scope, "steering") || o.Agent == "scripted" {
		return store.Binding{}, nil
	}
	name := stringValue(subjectObject(subjectObject(s["steering"])["credential"])["env"])
	value := os.Getenv(name)
	if !o.PlanOnly && value == "" {
		return store.Binding{}, failure(2, "QL11", "key_missing")
	}
	return store.Binding{Env: name, Value: value}, nil
}

func credentialMatches(value string, form strictjson.Object) bool {
	prefix := stringValue(form["prefix"])
	if !strings.HasPrefix(value, prefix) {
		return false
	}
	value = strings.TrimPrefix(value, prefix)
	number := func(v any) int {
		n, _ := new(big.Rat).SetString(fmt.Sprint(v))
		if n == nil || !n.IsInt() || !n.Num().IsInt64() {
			return -1
		}
		return int(n.Num().Int64())
	}
	lo, hi := number(form["length"]), number(form["length"])
	if r := subjectObject(form["length"]); r != nil {
		lo, hi = number(r["min"]), number(r["max"])
	}
	// QL11 measures the complete credential, prefix included.
	length := utf8.RuneCountInString(prefix) + utf8.RuneCountInString(value)
	if length < lo || length > hi {
		return false
	}
	alphabet := stringValue(form["alphabet"])
	if alphabet == "base64" {
		value = strings.TrimSuffix(strings.TrimSuffix(value, "="), "=")
	}
	for _, c := range []byte(value) {
		digit, lower, upper := c >= '0' && c <= '9', c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z'
		allowed := false
		switch alphabet {
		case "alnum":
			allowed = digit || lower || upper
		case "alnum-lower":
			allowed = digit || lower
		case "hex-lower":
			allowed = digit || c >= 'a' && c <= 'f'
		case "hex-upper":
			allowed = digit || c >= 'A' && c <= 'F'
		case "base64url":
			allowed = digit || lower || upper || c == '-' || c == '_'
		case "base64":
			allowed = digit || lower || upper || c == '+' || c == '/'
		case "printable":
			allowed = c >= 0x21 && c <= 0x7e
		case "digits":
			allowed = digit
		}
		if !allowed {
			return false
		}
	}
	return true
}

// liveFront verifies and consumes approval before starting collection.
// Approval verification precedes copy checks; consumption follows them.
func liveFront(o Options, d Dependencies, out io.Writer, result *Result, w *throwaway.Workspace, in snapshot, p plan.Plan, subjectBytes []byte, bindings []store.Binding, run func(LiveHomeGuard, map[string]throwaway.LiveCopy) (int, error)) (int, error) {
	if d.LivePreflight == nil {
		return 70, failure(70, "QE16", "live relay preflight hook required")
	}
	relayDigest, relayChanged, err := d.LivePreflight(w)
	if err != nil {
		return 70, err
	}
	st, err := durableStore(d)
	if err != nil {
		return 70, err
	}
	// Approval-only credentials never enter the subject or recording bindings.
	approvalBindings := append([]store.Binding(nil), bindings...)
	if o.claudeBinding.Env != "" {
		approvalBindings = append(approvalBindings, o.claudeBinding)
	}
	var doc strictjson.Object
	var digest string
	build := func(nonce string) (string, error) {
		request := "grade"
		if o.Anchor {
			request = "anchor"
		}
		var mcp any
		if in.MCPExecutable != nil {
			mcp = in.MCPExecutable.Digest
		}
		doc, err = p.StatedPlan(plan.StatedInput{Steering: o.steeringPlan, Request: request, Nonce: nonce, SubjectBytes: subjectBytes, BinaryDigest: in.Binary.Digest, RelayDigest: relayDigest, MCPDigest: mcp, RecordTo: recordingTarget(o.RecordTo)})
		if err != nil {
			return "", err
		}
		digest, err = plan.PlanDigest(doc)
		return digest, err
	}
	var nonce, approved string
	parts := strings.Split(o.Approve, ":")
	missing := o.Approve == "" && !o.ApproveSet
	interactive := missing && d.LiveConfirm != nil
	if o.PlanOnly || interactive {
		nonce, err = st.IssueApproval(d.Now(), approvalBindings, build)
		if err != nil {
			return 70, err
		}
	} else if missing {
		random := make([]byte, 16)
		if _, err = rand.Read(random); err != nil {
			return 70, err
		}
		nonce = hex.EncodeToString(random)
		if _, err = build(nonce); err != nil {
			return 70, err
		}
	} else {
		// Even a missing or malformed approval carries the rebuilt plan in
		// the QL60 report. No redeemable nonce is issued for such a refusal.
		nonce = strings.Repeat("0", 32)
		if len(parts) == 4 {
			approved = parts[0]
			if approvalHex(parts[3], 32) {
				nonce = parts[3]
			}
		}
		if _, err = build(nonce); err != nil {
			return 70, err
		}
	}
	result.statedPlan = doc
	totals := subjectObject(doc["totals"])
	approval := fmt.Sprintf("%s:%v:%v:%s", digest, totals["calls"], totals["cost"], nonce)
	result.Live = strictjson.Object{"grade_id": nil, "summary": strictjson.Object{"plan": strictjson.Object{"digest": digest, "calls": totals["calls"], "cost": totals["cost"], "unit": totals["unit"]}, "recording_digest": nil, "complete": false, "families": strictjson.Array{}, "behaviours": strictjson.Array{}, "exchanges": strictjson.Array{}, "refusals": strictjson.Array{}, "authored": strictjson.Object{"judged": strictjson.Number("0"), "not_measured": strictjson.Number("0")}, "refusals_not_kept": strictjson.Number("0"), "cost_report": nil}}
	show := func(writer io.Writer, json bool) error {
		// QL26 contains declarations and computed fields, never credential
		// values. Stream masking must not change its numbers or approval bytes.
		writer = record.RawWriter(writer)
		b, e := jcs.Canonical(doc)
		if e != nil {
			return e
		}
		if !json {
			b = []byte(ApprovalLine(nil, "%s", doc))
		}
		if _, e = writer.Write(append(b, '\n')); e != nil {
			return e
		}
		if !json {
			_, e = fmt.Fprintf(writer, "Plan digest: %s\nNonce: %s\n", digest, nonce)
			if e == nil && o.PlanOnly {
				_, e = fmt.Fprintf(writer, "--approve %s\n", approval)
			}
		}
		return e
	}
	// Check the named nonce before sweeping: an expired pending nonce
	// must report nonce_expired on this run, then become unknown.
	var approvalErr error
	if !o.PlanOnly && !missing && slices.Contains(o.Scope, "steering") && o.SteeringCap == "" {
		// QL59 tries a missing approval before the no-cap condition: a grade
		// with no approval falls through to show its plan, then refuses.
		approvalErr = failure(2, "QL27", "steering_cap_missing")
	} else if !o.PlanOnly && !missing {
		switch {
		case o.Approve == "" && !o.ApproveSet:
			approvalErr = failure(2, "QL27", "approval_missing")
		case len(parts) != 4:
			approvalErr = failure(2, "QL27", "approval_mismatch")
		default:
			calls, ok := new(big.Rat).SetString(parts[1])
			plannedCalls, _ := new(big.Rat).SetString(fmt.Sprint(totals["calls"]))
			cost, cok := new(big.Rat).SetString(parts[2])
			plannedCost, _ := new(big.Rat).SetString(stringValue(totals["cost"]))
			if !approvalHex(parts[0], 64) || !approvalHex(parts[3], 32) || !ok || !cok || !approvalDecimal(parts[1], false) || !approvalDecimal(parts[2], true) || calls.Cmp(plannedCalls) != 0 || cost.Cmp(plannedCost) != 0 {
				approvalErr = failure(2, "QL27", "approval_mismatch")
			} else {
				approvalErr = st.VerifyApproval(nonce, approved, digest, d.Now(), approvalBindings)
			}
		}
	}
	if err := st.SweepApprovals(d.Now()); err != nil {
		return 70, err
	}
	if approvalErr != nil {
		var e *store.ApprovalError
		if errors.As(approvalErr, &e) {
			return 2, failure(2, "QL27", e.Cause)
		}
		var gradeErr *Error
		if errors.As(approvalErr, &gradeErr) {
			return gradeErr.Code, approvalErr
		}
		return 70, approvalErr
	}
	if o.PlanOnly {
		if err := show(out, o.JSON); err != nil {
			return 70, err
		}
		for _, line := range planNotices(doc, o.claudeBinding.Env, o.claudeBinding.Value != "") {
			if _, err := io.WriteString(d.Stderr, Escape(line)+"\n"); err != nil {
				return 70, err
			}
		}
		return 6, nil
	}
	if o.Approve == "" {
		if err := show(d.Stderr, false); err != nil {
			return 70, err
		}
		// No relay has started yet; publish the masked plan before asking for input.
		if flusher, ok := d.Stderr.(interface{ Flush() error }); ok {
			if err := flusher.Flush(); err != nil {
				return 70, err
			}
		}
		if d.LiveConfirm == nil {
			return 2, failure(2, "QL27", "approval_missing")
		}
		yes, e := d.LiveConfirm()
		if e != nil {
			return 70, e
		}
		if !yes {
			if err := st.ConsumeApproval(nonce, digest, digest, d.Now(), approvalBindings); err != nil {
				return 70, err
			}
			return 2, failure(2, "QL27", "approval_declined")
		}
		approved = digest
	}
	approvalError := func(err error) (int, error) {
		var e *store.ApprovalError
		if errors.As(err, &e) {
			return 2, failure(2, "QL27", e.Cause)
		}
		return 70, err
	}
	if err = st.VerifyApproval(nonce, approved, digest, d.Now(), approvalBindings); err != nil {
		return approvalError(err)
	}
	copies := map[string]throwaway.LiveCopy{}
	if err = stageLiveInputs(w, in, copies); err != nil {
		return 70, err
	}
	if slices.Contains(o.Scope, "steering") && o.Agent != "scripted" {
		installed := o.steeringPlan.ClaudeCode
		copy, _, copyErr := w.StageClaude(stringValue(installed["path"]))
		if copyErr != nil {
			// An executable removed or moved after approval is a changed
			// copy (errata E-23). Any other copy failure stays a fault.
			if errors.Is(copyErr, throwaway.ErrClaudeExecutableMissing) {
				return 70, failure(70, "QL21", "copy_changed")
			}
			return 70, copyErr
		}
		digest := fmt.Sprintf("%x", copy.Sum)
		if digest != stringValue(installed["digest"]) {
			return 70, failure(70, "QL21", "copy_changed")
		}
		if d.SteeringCopy != nil {
			d.SteeringCopy(store.ClaudeCodeCopy{Path: copy.Path, Digest: digest})
		}
	}
	changed, err := relayChanged()
	if err != nil || changed {
		return 70, failure(70, "QL21", "copy_changed")
	}
	if d.LiveGuard == nil {
		return 70, failure(70, "QE16", "live home guard hook required")
	}
	var guard LiveHomeGuard
	if len(o.Scope) != 1 || o.Scope[0] != "steering" {
		guard, err = d.LiveGuard(in.Subject)
		if err != nil {
			return 70, err
		}
	}
	if d.LiveRecordingLocation != nil {
		values := map[string]string{}
		for _, b := range bindings {
			values[b.Env] = b.Value
		}
		if err := d.LiveRecordingLocation(o.RecordTo, in.Subject, values); err != nil {
			return 2, err
		}
	}
	if err = st.ConsumeApproval(nonce, approved, digest, d.Now(), approvalBindings); err != nil {
		return approvalError(err)
	}
	changed, err = relayChanged()
	if err != nil || changed {
		return 70, failure(70, "QL29", "copy_changed")
	}
	result.Live["approval"] = strictjson.Object{"kind": "digest", "plan_digest": digest, "nonce_sha256": store.NonceDigest(nonce)}
	if o.Approve == "" {
		subjectObject(result.Live["approval"])["kind"] = "interactive"
	}
	if slices.Contains(o.Scope, "steering") {
		subjectObject(result.Live["approval"])["steering_cap"] = subjectObject(doc["steering"])["cap"]
	}
	result.Live["causes"] = strictjson.Array{}
	result.Live["statements"] = strictjson.Array{"This grade ran without filesystem confinement; the home was set by environment only.", "Traffic bypassing the base URL was not observed, except by the declared bypass signals."}
	return run(guard, copies)
}

func stageLiveInputs(w *throwaway.Workspace, in snapshot, copies map[string]throwaway.LiveCopy) error {
	stage := func(path, digest string, executable bool) error {
		c, err := w.StageLive(path, executable, in.SubjectDirectory)
		if err != nil || fmt.Sprintf("%x", c.Sum) != digest {
			return failure(70, "QL21", "copy_changed")
		}
		copies[path] = c
		changed, err := c.Changed()
		if err != nil || changed {
			return failure(70, "QL21", "copy_changed")
		}
		return nil
	}
	if in.Binary.Path != "" {
		if err := stage(in.Binary.Path, in.Binary.Digest, true); err != nil {
			return err
		}
	}
	if in.MCPExecutable != nil {
		if err := stage(in.MCPExecutable.Path, in.MCPExecutable.Digest, true); err != nil {
			return err
		}
	}
	names := make([]string, 0, len(in.DeclaredFiles))
	for n := range in.DeclaredFiles {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		_, executable := in.Executables[n]
		if err := stage(in.DeclaredFiles[n], in.FileDigests[n], executable); err != nil {
			return err
		}
	}
	if in.SeedDirectory != "" {
		_, snapshot, err := w.StageLiveSeed(in.SeedDirectory)
		if err != nil || snapshot.Unreadable || snapshot.Incomplete {
			return failure(70, "QL21", "copy_changed")
		}
		entries := []plan.Entry{}
		for _, e := range snapshot.Entries {
			if e.Unreadable || e.Kind != "file" && e.Kind != "directory" {
				return failure(70, "QL21", "copy_changed")
			}
			entries = append(entries, plan.Entry{Path: e.Path, Directory: e.Kind == "directory", Digest: e.Digest})
		}
		want, err := plan.SeedDigest(in.Seed)
		if err != nil {
			return err
		}
		got, err := plan.SeedDigest(entries)
		if err != nil || got != want {
			return failure(70, "QL21", "copy_changed")
		}
	}
	return nil
}

func approvalHex(s string, length int) bool {
	if len(s) != length {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func approvalDecimal(s string, point bool) bool {
	if s == "" {
		return false
	}
	digits, points := 0, 0
	for _, c := range s {
		if c >= '0' && c <= '9' {
			digits++
			continue
		}
		if c == '.' && point {
			points++
			if points == 1 {
				continue
			}
		}
		return false
	}
	if digits == 0 || points > 0 && (s[0] == '.' || s[len(s)-1] == '.' || s[len(s)-1] == '0') {
		return false
	}
	return len(s) == 1 || s[0] != '0' || s[1] == '.'
}

// liveCollect owns the transport closer before collection can invoke a subject.
func liveCollect(p plan.Plan, source observe.LiveSource, w *throwaway.Workspace, d Dependencies, planned Planned) ([]collect.Check, error) {
	return collect.CollectLive(p, source, collect.Options{Workspace: w, RunDirectory: w.Path(), CanaryDrawn: d.Masker.AddCanary, SeedDirectory: planned.SeedDirectory, PathCreated: d.PathCreated})
}

// liveJudgeCounts reads the judge's results, never evidence-side resolutions.
func liveJudgeCounts(p plan.Plan, output strictjson.Object, live strictjson.Object, collected []collect.Check) {
	if live == nil {
		return
	}
	auth := map[string]bool{}
	for _, check := range collected {
		// QL50 reads only this check's invocations, never captures of earlier steps.
		for _, invocation := range check.Invocations {
			if invocation.Run.Live == nil {
				continue
			}
			for _, exchange := range invocation.Run.Live.Exchanges {
				if exchange.Class == "answered" && (exchange.Status == 401 || exchange.Status == 403) {
					auth[check.Plan.ID] = true
				}
			}
		}
	}
	byID := map[string]strictjson.Object{}
	for _, v := range subjectArray(output["checks"]) {
		c := subjectObject(v)
		byID[stringValue(c["id"])] = c
	}
	type counts struct{ judged, unmeasured, qualifying int }
	families := map[string]counts{}
	behaviours := map[string]counts{}
	authored := counts{}
	for _, ch := range p.Checks {
		result := byID[ch.ID]
		if result == nil {
			continue
		}
		add := func(c counts) counts {
			if result["result"] == "unobserved" {
				c.unmeasured++
			} else {
				c.judged++
			}
			return c
		}
		family := stringValue(ch.Preimage["family"])
		if family == "" {
			authored = add(authored)
		} else {
			families[family] = add(families[family])
		}
		behaviour, qualifying := ch.Behaviour, ch.Qualifying
		if auth[ch.ID] && ch.Required["crediting"] == true {
			behaviour, qualifying = "auth_and_errors", true
		}
		if qualifying {
			c := behaviours[behaviour]
			c.qualifying++
			c = add(c)
			behaviours[behaviour] = c
		}
	}
	n := func(i int) strictjson.Number { return strictjson.Number(fmt.Sprint(i)) }
	summary := subjectObject(live["summary"])
	summary["authored"] = strictjson.Object{"judged": n(authored.judged), "not_measured": n(authored.unmeasured)}
	summary["families"] = strictjson.Array{}
	for _, family := range []string{"discovery", "bare", "byte_bound", "exit_codes", "store_unchanged", "determinism", "source_label", "error_path", "mcp", "sync", "key_leak", "exclusion"} {
		c := families[family]
		if c.judged+c.unmeasured == 0 {
			continue
		}
		summary["families"] = append(subjectArray(summary["families"]), strictjson.Object{"family": family, "judged": n(c.judged), "not_measured": n(c.unmeasured)})
	}
	summary["behaviours"] = strictjson.Array{}
	for _, behaviour := range []string{"response_handling", "sync", "mcp", "auth_and_errors"} {
		c := behaviours[behaviour]
		if c.qualifying == 0 {
			continue
		}
		summary["behaviours"] = append(subjectArray(summary["behaviours"]), strictjson.Object{"behaviour": behaviour, "qualifying": n(c.qualifying), "judged": n(c.judged)})
	}
}

func recordingTarget(path string) any {
	if path == "" {
		return nil
	}
	return path
}

func resolveRecordingTarget(path string) (string, error) {
	return throwaway.ResolveRecordingTarget(path)
}
