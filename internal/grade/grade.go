// Package grade owns the ordered collection pipeline and its exit funnel.
package grade

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
	"unicode/utf16"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/ruleset"
	"github.com/vinnyp/press-quality-lab/internal/scorecard"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// ComputationWarning is shown before grading and in command documentation (QA5).
const ComputationWarning = "Warning: grading another person's subject file runs their computations on this machine."

// LiveWarning and ReplayWarning describe the unconfined modes (QL45).
const LiveWarning = "Warning: in live, the subject and the computations run unconfined with the user's privileges and with the real key."
const ReplayWarning = "Warning: in replay, the subject and the computations run unconfined with the user's privileges."

type Options struct {
	Agent, AgentScript, SteeringCap    string
	steeringPlan                       plan.SteeringPlanInput
	claudeBinding                      store.Binding
	TrialStore                         string
	Mode                               plan.Mode
	RecordTo                           string
	ReplayFrom                         string
	PlanOnly                           bool
	Approve                            string
	ApproveSet                         bool
	SubjectFile                        string
	Scope                              []string
	Baseline, Retired, Accept          string
	Anchor, Scripted, JSON             bool
	NamedListSet                       bool
	BaselineSet, RetiredSet, AcceptSet bool
}

// Error carries a classified failure without exiting the process.
type Error struct {
	Code        int
	Rule, Cause string
}

func (e *Error) RuleID() string                   { return e.Rule }
func (e *Error) Error() string                    { return "rejected: " + e.Rule + ": " + e.Cause }
func failure(code int, rule, cause string) *Error { return &Error{code, rule, cause} }

// LiveHomeGuard preserves the pre-run metadata snapshot without coupling the
// pipeline to the process launcher. The command supplies *unconfined.Guard.
type LiveHomeGuard interface {
	Changes() ([]string, error)
}

// Dependencies exposes effects, including identity before any store resolution.
// Source is constructed inside the funnel. Its trace closes only after groups
// end and the collector stops; otherwise a stuck collector may still hold it.
type Dependencies struct {
	// Rules describes the embedded rules before subject access.
	Rules func() (ruleset.Result, error)
	// OfflineForeignBaseline prints QR22's message before the refusal.
	OfflineForeignBaseline func(Planned) error
	// OfflineApproval runs after the pre-check, before source construction or controls.
	OfflineApproval func(Planned) error
	// approvalNonce is retained across store opens until the approval row reads it.
	approvalNonce    string
	ReadReplay       func(string, string, string) (*ReplaySet, error)
	ReplaySetRemoved func(string) (bool, error)
	// Standing prepares the immutable list before subject processing.
	Standing     func() (func(Host, observe.Controls) Standing, error)
	BinaryCommit func() string
	// Prepare reads scripted inputs before the named list and subject (QE23).
	Prepare        func() (func() error, error)
	Result         *Result
	WithdrawalNote func(strictjson.Object) []string
	CollectorWait  time.Duration // Zero uses the five-second production bound.
	EndGroups      func(*throwaway.Workspace, io.Writer) error
	Remove         func(*throwaway.Workspace) error
	// Workspace is constructed after root refusal, inside the exit funnel.
	Workspace func() (*throwaway.Workspace, error)
	Host      func() (Host, error)
	// Builder is carried for command wiring; grade.Run never reads it.
	Builder     Builder
	PathCreated func(string)
	Stderr      io.Writer
	Masker      *record.Masker
	// Signals permits deterministic tests; nil subscribes to the four signals.
	Signals           <-chan os.Signal
	OpenSystemFile    func(string) (*os.File, error) // Nil opens absolute computation executables nonblocking.
	ResolveSystemFile func(string) (string, error)
	StatSystemFile    func(string) (os.FileInfo, error)
	CopySystemFile    func(io.Writer, io.Reader) (int64, error)
	StatInput         func(string) (os.FileInfo, error)
	SystemPath        func(string) bool
	AccountHome       func() (string, error) // Nil uses the system account record, never an environment fallback.
	IDs               func() (real, effective int)
	Open              func(string) (io.ReadCloser, error)
	// LiveSource is constructed by cmd/pql with its relay dependency. Its closer
	// owns relay shutdown; grade never imports the launcher or relay packages.
	LiveRecordingLocation func(string, subject.File, map[string]string) error
	LivePreflight         func(*throwaway.Workspace) (string, func() (bool, error), error)
	LiveGuard             func(subject.File) (LiveHomeGuard, error)
	LiveConfirm           func() (bool, error)
	LiveSource            func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error)
	Source                func(Planned, *throwaway.Workspace) (observe.Source, func() error, error)
	Judge                 func([]byte) ([]byte, int)
	ReadStoreRoot         func() (string, error)
	ConfigureTrials       func(*store.TrialStore)
	// SteeringPreflight checks LS37 and returns the installed executable identity.
	SteeringPreflight func() (plan.Object, error)
	// SteeringCopy hands the approved private copy to the live agent constructor.
	SteeringCopy func(store.ClaudeCodeCopy)
	// SteeringCredential hands the value only to the live agent constructor.
	SteeringCredential func(string)
	SteeringSampling   func([]byte) (any, error)
	SteeringRun        func(Planned, *throwaway.Workspace, observe.LiveSource, *store.TrialStore, string, store.Recovery) (record.SteeringInput, error)
	StopOrphan         func(store.ProcessRecord) (bool, error)
	Now                func() time.Time
	SteeringNow        func() time.Time
	StoreRoot          func() (string, error)
	Write              func(store.Record) error
	Collect            func(plan.Plan, observe.Source) ([]collect.Check, error)
}

func UserIDs() (int, int) { return os.Getuid(), os.Geteuid() }

func defaults(d Dependencies) Dependencies {
	if d.Rules == nil {
		d.Rules = ruleset.Current
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.SteeringNow == nil {
		d.SteeringNow = d.Now
	}
	if d.CollectorWait <= 0 {
		d.CollectorWait = 5 * time.Second
	}
	if d.EndGroups == nil {
		d.EndGroups = (*throwaway.Workspace).EndGroups
	}
	if d.Remove == nil {
		d.Remove = (*throwaway.Workspace).Remove
	}
	if d.Workspace == nil {
		d.Workspace = throwaway.Begin
	}
	if d.Stderr == nil {
		d.Stderr = os.Stderr
	}
	if d.IDs == nil {
		d.IDs = UserIDs
	}
	if d.Open == nil {
		d.Open = openInput
	}
	if d.Host == nil {
		d.Host = readHost
	}
	if d.Judge == nil {
		d.Judge = judge.Judge
	}
	if d.StoreRoot == nil {
		d.StoreRoot = store.ApplicationSupportRoot
	}
	return d
}

// Run has one exit funnel. No collection goroutine can escape its recovery.
func Run(o Options, d Dependencies, out io.Writer) (code int, err error) {
	code = 70
	if o.Mode == plan.LiveMode && slices.Contains(o.Scope, "steering") {
		if d.EndGroups == nil {
			d.EndGroups = (*throwaway.Workspace).EndSteeringGroups
		}
		if d.Workspace == nil {
			d.Workspace = throwaway.BeginSteering
		}
	}
	var subjectLock *store.SubjectLock
	var trials *store.TrialStore
	var claudeMasker *livemask.Masker
	var steeringRun *record.SteeringInput
	var steeringPreview *record.SteeringInput
	var steeringSection strictjson.Object
	var steeringDeleted []int
	defer func() {
		if subjectLock != nil {
			if e := subjectLock.Close(); e != nil {
				code = 70
				err = errors.Join(err, e)
			}
		}
	}()
	var closeRecording func() error
	var closeSource func() error
	var stopStartupSource bool
	var waitCollector func() error
	groupsEnded := true
	var workspace *throwaway.Workspace
	var decided strictjson.Object
	var display record.EvidenceCopy
	var postJudgeFaults []string
	var baselineInUse bool
	var notes []string
	var result = Result{Mode: "offline", Offline: emptyOffline()}
	if o.Mode.IsLive() {
		result.Mode = gradeMode(o.Mode)
		result.Offline = nil
	}
	var refreshLiveSummary func() error
	var refreshGate func()
	d = defaults(d)
	if parts := strings.Split(o.Approve, ":"); len(parts) == 4 && approvalHex(parts[3], 32) {
		d.approvalNonce = parts[3]
	}
	if d.Masker == nil {
		d.Masker = record.NewMasker(nil, nil)
	}
	maskedOut, maskedErr := d.Masker.Writer(out), d.Masker.Writer(d.Stderr)
	out, d.Stderr = maskedOut, maskedErr
	defer func() {
		if flushErr := errors.Join(maskedOut.Flush(), maskedErr.Flush()); flushErr != nil {
			code = 70
			err = errors.Join(err, flushErr)
		}
		if err != nil {
			if result.Live != nil {
				subjectObject(result.Live["summary"])["complete"] = false
			}
			err = maskedError{err, d.Masker}
		}
	}()
	signals := d.Signals
	if signals == nil {
		ch := make(chan os.Signal, 4)
		for _, sig := range []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT} {
			if !signal.Ignored(sig) {
				signal.Notify(ch, sig)
			}
		}
		defer signal.Stop(ch)
		signals = ch
	}
	interrupted := false
	defer func() {
		// A refusal of QL59's table is classified before the run is called an
		// engine fault: it is no fault, and LS34 still asks for its lines.
		engineFault := code == 70 && err != nil && !(o.Mode.IsLive() && isRefusalError(err))
		add := func(rule string, cause error, fault bool) {
			if cause != nil {
				engineFault = engineFault || fault
				if decided != nil && rule != "QE20" && rule != "QH23" {
					postJudgeFaults = append(postJudgeFaults, d.Masker.Mask(cause.Error()))
				}
				err = errors.Join(failure(70, rule, cause.Error()), err)
				code = 70
			}
		}
		if p := recover(); p != nil {
			add("QE16", fmt.Errorf("engine panic: %v", p), true)
		}
		// Cleanup remains interruptible even when a filesystem operation blocks.
		step := func(fn func() error) error {
			done := make(chan error, 1)
			go func() { done <- closeSafely(fn) }()
			for {
				select {
				case e := <-done:
					return e
				case sig := <-signals:
					if interrupted {
						os.Exit(70)
					}
					interrupted = true
					add("QE16", fmt.Errorf("interrupted by %s", sig), false)
				}
			}
		}
		// A startup refusal has started no subject. Stop its relay gracefully
		// before ending groups, so cleanup does not manufacture a relay fault.
		if stopStartupSource && closeSource != nil {
			add("QE16", step(closeSource), true)
			closeSource = nil
		}
		if workspace != nil {
			if endErr := step(func() error { return d.EndGroups(workspace, d.Stderr) }); endErr != nil {
				groupsEnded = false
				add("QH23", endErr, true)
			}
		}
		if waitCollector != nil {
			if waitErr := step(waitCollector); waitErr != nil {
				var ended *collectorEndedError
				if !errors.As(waitErr, &ended) {
					groupsEnded = false
				}
				add("QH23", waitErr, true)
			}
		}
		if closeSource != nil && groupsEnded {
			add("QE16", step(closeSource), true)
		}
		if closeRecording != nil && groupsEnded {
			add("QE16", step(closeRecording), true)
		}
		if workspace != nil {
			if groupsEnded {
				if removeErr := step(func() error { return d.Remove(workspace) }); removeErr != nil {
					groupsEnded = false
					add("QE20", removeErr, true)
				}
			}
			if !groupsEnded {
				cleanup := d.Masker.Mask("cleanup failed; directory left behind: " + workspace.Path())
				if decided != nil {
					postJudgeFaults = append(postJudgeFaults, cleanup)
				}
				var reportErr error
				if decided == nil || o.JSON {
					_, reportErr = io.WriteString(d.Stderr, Escape(cleanup)+"\n")
				}
				add("QE20", reportErr, true)
			}
		}
		select {
		case sig := <-signals:
			if interrupted {
				os.Exit(70)
			}
			add("QE16", fmt.Errorf("interrupted by %s", sig), false)
		default:
		}
		if err != nil && baselineInUse {
			_, reportErr := io.WriteString(d.Stderr, "new baseline is in use\n")
			err = errors.Join(err, reportErr)
		}
		if err != nil {
			var classified *Error
			if errors.As(err, &classified) {
				code = classified.Code
			} else {
				classified = classify(err)
				err = classified
				code = classified.Code
			}
		}
		if err != nil && o.Mode.IsLive() {
			var e *Error
			if errors.As(err, &e) && isLiveRefusal(e) {
				result.Refusal = strictjson.Object{"rule": e.Rule, "cause": e.Cause}
			}
		}
		if refreshLiveSummary != nil {
			add("QE16", refreshLiveSummary(), true)
		}
		if refreshGate != nil {
			refreshGate()
		}
		preview := steeringRun == nil && result.statedPlan != nil && steeringPreview != nil
		if preview {
			steeringRun = steeringPreview
			stated := subjectObject(result.statedPlan["steering"])
			var disclosureErr error
			steeringRun.Disclosures, disclosureErr = SteeringDisclosures(*steeringRun, stated, steeringSection, steeringStrings(stated["forwarded"]))
			if disclosureErr != nil {
				code = 70
				err = errors.Join(err, disclosureErr)
			}
			for _, trial := range result.recovery.Trials {
				steeringRun.Added = append(steeringRun.Added, record.SteeringTrial{Prompt: trial.Prompt, Observation: SteeringObservation(trial, "")})
			}
			for _, launch := range result.recovery.LaunchFailures {
				if launch.Row != nil {
					steeringRun.Failures = append(steeringRun.Failures, record.SteeringLaunchFailure{Launch: int(launch.Launch), Prompt: launch.Prompt, Row: *launch.Row})
				}
			}
		}
		result.SteeringRequested = o.Mode == plan.LiveMode && slices.Contains(o.Scope, "steering")
		if d.Result != nil {
			*d.Result = result
		}
		if decided == nil && err != nil && !o.JSON {
			for _, line := range result.rejectionNotes() {
				if _, e := io.WriteString(d.Stderr, Escape(d.Masker.Mask(line))+"\n"); e != nil {
					code = 70
					err = errors.Join(err, e)
				}
			}
		}
		if decided != nil {
			standingNotes := result.standingNotes()
			for _, line := range standingNotes {
				notes = append(notes, d.Masker.Mask(line))
			}
			var printErr error
			if o.JSON {
				_, printErr = record.RawWriter(out).Write(terminalJSON(strictjson.Write(decided["judge_output"])))
			} else {
				printErr = scorecard.Render(record.RawWriter(out), decided, display, Escape, postJudgeFaults, notes)
			}
			if printErr != nil {
				engineFault = true
				code = 70
				err = errors.Join(err, printErr)
			}
		}
		if steeringRun != nil && !engineFault && err == nil {
			for _, line := range setupNotice(*steeringRun) {
				if _, e := io.WriteString(d.Stderr, Escape(d.Masker.Mask(line))+"\n"); e != nil {
					code = 70
					err = errors.Join(err, e)
				}
			}
		}
		if steeringRun != nil && !o.JSON && !engineFault {
			var lineErr error
			if steeringRun.Kept == nil {
				if steeringRun.FrozenAfter == nil {
					steeringRun.Kept = map[steering.PoolKey]bool{}
				} else {
					var part steering.JudgePart
					part, lineErr = steering.BuildBoundedPart(steeringRun.Prompts, steeringRun.Pools, steeringRun.Tier)
					if lineErr == nil {
						steeringRun.Kept = part.Kept
					}
				}
			}
			var member strictjson.Object
			if lineErr == nil {
				member, lineErr = record.Steering(*steeringRun)
			}
			if preview && lineErr == nil {
				member["stop"] = nil
			}
			var unrequired strictjson.Array
			if lineErr == nil {
				unrequired, lineErr = record.SteeringUnrequiredPools(*steeringRun)
			}
			if lineErr == nil {
				var lines []string
				lines, lineErr = scorecard.SteeringLines(scorecard.SteeringLinesInput{Record: member, Unrequired: unrequired, Deleted: steeringDeleted, Recovered: func() []int {
					out := []int{}
					for _, v := range steeringRun.Added {
						if v.Observation.Recovered {
							out = append(out, v.Observation.Launch)
						}
					}
					return out
				}()})
				for _, line := range lines {
					if _, e := fmt.Fprintln(record.RawWriter(out), Escape(line)); e != nil {
						lineErr = errors.Join(lineErr, e)
					}
				}
			}
			if lineErr != nil {
				code = 70
				err = errors.Join(err, lineErr)
			}
		}
		if e := result.recoveryLines(out, o.JSON || steeringRun != nil || engineFault); e != nil {
			code = 70
			err = errors.Join(err, e)
		}
	}()

	_, effective := d.IDs()
	if effective == 0 {
		return 70, failure(70, "QH3", "effective user is root")
	}
	rules, rulesErr := d.Rules()
	if rulesErr != nil {
		return 70, failure(70, "QR20", rulesErr.Error())
	}
	result.Rules = &rules
	if d.Prepare != nil {
		closeSource, err = d.Prepare()
		if err != nil {
			return 2, err
		}
	}
	if o.NamedListSet {
		return 2, failure(2, "QR6", "named list override refused")
	}
	computeStanding := func(h Host, _ observe.Controls) Standing {
		commit := h.BinaryCommit
		if commit == "" {
			commit = "unknown"
		}
		return Standing{Standing: "flagged", List: ListIdentity{"1", fmt.Sprintf("%x", sha256.Sum256([]byte("{\"format_version\":\"1\"}\n")))}, BinaryCommit: commit, Promotions: []PromotionRef{}}
	}
	var listErr error
	if d.Standing != nil {
		computeStanding, listErr = d.Standing()
	}
	if listErr != nil {
		return 70, failure(70, "QR6", listErr.Error())
	}
	workspace, err = d.Workspace()
	if err != nil {
		return 70, err
	}
	workspace.PathCreated = d.PathCreated
	workspace.RecordPath(workspace.Path())
	canonical, pathErr := physicalSubjectPath(o.SubjectFile)
	if pathErr != nil {
		return 2, failure(2, "QS2", "subject file unreadable")
	}
	var subjectInfo os.FileInfo
	data, err := readFile(canonical, func(path string) (io.ReadCloser, error) {
		f, e := d.Open(path)
		if e != nil {
			return nil, e
		}
		if descriptor, ok := f.(interface{ Stat() (os.FileInfo, error) }); ok {
			subjectInfo, e = descriptor.Stat()
			if e != nil {
				return nil, errors.Join(e, f.Close())
			}
		} else {
			return nil, errors.Join(errors.New("subject reader cannot be statted"), f.Close())
		}
		return f, nil
	})
	if err != nil {
		return 2, failure(2, "QS2", "subject file unreadable: "+err.Error())
	}
	var in snapshot
	var inputErr error
	s, parseErr := subject.ParseWithFiles(data, func(s subject.File) []string {
		in, inputErr = planningInputWith(o, s, inputAccess{resolveAbsolute: d.ResolveSystemFile, statAbsolute: d.StatSystemFile, copyAbsolute: d.CopySystemFile, canonical: canonical, subjectInfo: subjectInfo, stat: d.StatInput, systemPath: d.SystemPath, home: d.AccountHome, openAbsolute: d.OpenSystemFile})
		var refusal *Error
		if errors.As(inputErr, &refusal) && refusal.Code == 2 {
			return []string{refusal.Rule}
		}
		return nil
	})
	if parseErr != nil {
		return 2, failure(2, parseErr.Rule, "invalid subject file")
	}
	if inputErr != nil {
		return 70, inputErr
	}
	if !o.Mode.IsLive() {
		result.Offline["unstated"] = offlineUnstated(s, nil, d.Masker)
	}
	var bindings []store.Binding
	var steeringSampling any
	if o.Mode.IsLive() {
		bindings, err = liveDeclarationsWithCredentials(o, s, d.Masker, func() error {
			if o.Mode == plan.LiveMode && slices.Contains(o.Scope, "steering") {
				if o.Agent != "scripted" {
					if d.SteeringPreflight == nil {
						return failure(2, "LS37", "agent_unavailable")
					}
					o.steeringPlan.ClaudeCode, err = d.SteeringPreflight()
					return err
				}
				o.steeringPlan.Script, err = readFile(o.AgentScript, openInput)
				if err != nil {
					return failure(2, "LS37", "agent_script_unreadable")
				}
				if d.SteeringSampling != nil {
					steeringSampling, err = d.SteeringSampling(o.steeringPlan.Script)
					if err != nil {
						return failure(2, "LS37", "agent_script_unreadable")
					}
				}
			}
			return nil
		}, func() error {
			o.claudeBinding, err = readClaudeCredential(o, s)
			if err == nil && o.claudeBinding.Env != "" {
				claudeMasker = livemask.NewClaudeCredential(o.claudeBinding.Value)
				d.Masker.SetClaudeCredential(claudeMasker)
			}
			return err
		})
		if err != nil {
			return 2, err
		}
		if o.claudeBinding.Env != "" && d.SteeringCredential != nil {
			d.SteeringCredential(o.claudeBinding.Value)
		}
	}

	if !o.Mode.IsLive() {
		for _, command := range subjectArray(s["commands"]) {
			for _, v := range subjectObject(subjectObject(subjectObject(command)["refusal"])["env"]) {
				if value, ok := v.(string); ok {
					d.Masker.AddDeclared(value)
				}
			}
		}
		for _, setting := range subjectArray(s["offline"]) {
			d.Masker.AddStdin(stringValue(subjectObject(setting)["stdin"]))
			for _, v := range subjectObject(subjectObject(setting)["env"]) {
				if value, ok := v.(string); ok {
					d.Masker.AddDeclared(value)
				}
			}
		}
	}
	var replaySet *ReplaySet
	var replayReadErr error
	if o.Mode == plan.ReplayMode {
		l := subjectObject(s["live"])
		if d.ReadReplay == nil {
			return 70, failure(70, "QE16", "replay reader hook required")
		}
		replaySet, replayReadErr = d.ReadReplay(o.ReplayFrom, stringValue(l["origin"]), stringValue(l["base_path"]))
	}
	var chosen strictjson.Object
	retired, accepted := strictjson.Array{}, strictjson.Array{}
	if !o.PlanOnly && (o.BaselineSet || o.Baseline != "") {
		chosen, err = namedBaseline(o.Baseline, d)
		if err != nil {
			return 2, err
		}
	}
	if !o.PlanOnly && (o.RetiredSet || o.Retired != "") {
		retired, err = namedIDs(o.Retired, d)
		if err != nil {
			return 2, err
		}
	}
	if !o.PlanOnly && (o.AcceptSet || o.Accept != "") {
		accepted, err = namedIDs(o.Accept, d)
		if err != nil {
			return 2, err
		}
	}
	if !o.PlanOnly && !o.BaselineSet && o.Baseline == "" && (o.Mode != plan.ReplayMode || replaySet != nil && replaySet.Digest != "") {
		if d.ReadStoreRoot == nil {
			return 70, failure(70, "QE17", "store read hook required")
		}
		root, rootErr := d.ReadStoreRoot()
		if rootErr != nil {
			return 70, failure(70, "QE17", "store root unreadable")
		}
		lane := "offline"
		if o.Mode.IsLive() {
			lane = "live"
		}
		if o.Mode == plan.ReplayMode {
			lane = ""
			if replaySet != nil && replaySet.Digest != "" {
				lane = "replay/" + replaySet.Digest
			}
		}
		if lane != "" {
			chosen, err = store.ReadBaselineLane(root, canonical, lane)
		}
		if err != nil {
			return 70, failure(70, "QE17", err.Error())
		}
	}
	if o.Mode == plan.ReplayMode && chosen != nil {
		if err := replayBaseline(chosen, replaySet, d.ReplaySetRemoved); err != nil {
			return 2, err
		}
	}
	foreign := ""
	if !o.Mode.IsLive() && chosen != nil {
		foreign, err = foreignBaseline(chosen, rules)
		if err != nil {
			return 70, err
		}
		if foreign != "" && o.Anchor {
			chosen, retired, accepted = nil, strictjson.Array{}, strictjson.Array{}
			result.ForeignBaseline = foreign
			notes = append(notes, foreignBaselineNote(foreign))
		}
	}
	fixed := in.Input
	fixed.Mode = o.Mode
	fixed.Baseline, fixed.Anchor = false, false
	p, err := plan.Build(fixed)
	if err != nil {
		return 70, err
	}
	result.Listed = listedFacts(p, o.Mode, s, nil, d.Masker)
	if foreign != "" && !o.Anchor {
		result.Refusal = strictjson.Object{"rule": "QR22", "cause": foreign}
		if d.OfflineForeignBaseline != nil {
			if err := d.OfflineForeignBaseline(Planned{Subject: s, Plan: p}); err != nil {
				return 70, err
			}
		}
		return 2, failure(2, "QR22", foreign)
	}
	if o.Mode.IsLive() {
		for _, note := range omissionNotes(p) {
			notes = append(notes, d.Masker.Mask(note))
		}
	}
	hostValue, hostErr := d.Host()
	if hostErr != nil {
		return 70, hostErr
	}
	if d.BinaryCommit != nil {
		hostValue.BinaryCommit = d.BinaryCommit()
	}
	host := hostValue.recordFields()
	result = Result{Rules: result.Rules, Offline: result.Offline, ForeignBaseline: result.ForeignBaseline, Listed: result.Listed, Mode: "offline", Host: hostValue, Standing: computeStanding(hostValue, observe.Controls{})}
	if o.Mode.IsLive() {
		result.Mode = gradeMode(o.Mode)
		result.Standing = Standing{Standing: "none"}
	}
	if o.Mode == plan.ReplayMode && replayReadErr != nil {
		return 2, failure(2, "QL55", "recording_unreadable")
	}
	if o.Mode == plan.LiveMode {
		st, e := durableStore(d)
		if e != nil {
			return 70, e
		}
		lock, e := st.LockSubject(canonical)
		if errors.Is(e, store.ErrSubjectLocked) {
			return 70, failure(70, "QL65", "subject_locked")
		}
		if e != nil {
			return 70, e
		}
		subjectLock = lock
		if o.TrialStore != "" {
			root, resolveErr := store.ResolveSteeringPath(o.TrialStore)
			if resolveErr != nil {
				return 70, resolveErr
			}
			trials, e = st.ScriptedTrials(root, d.Masker.Live())
		} else {
			trials, e = st.LiveTrials(d.Masker.Live())
		}
		if e != nil {
			return 70, e
		}
		trials.SetClaudeCredential(claudeMasker)
		if d.ConfigureTrials != nil {
			d.ConfigureTrials(trials)
		}
		recovery, e := trials.Recover(lock.Subject, d.SteeringNow(), d.StopOrphan)
		result.recovery = recovery
		if e != nil {
			return 70, e
		}
		if slices.Contains(o.Scope, "steering") {
			o.steeringPlan.Agent = o.Agent
			if o.SteeringCap != "" {
				o.steeringPlan.Cap = o.SteeringCap
			}
			snapshot, snapshotErr := ReadSteeringSnapshot(trials, lock.Subject, s, steeringSampling, o.Scope)
			if snapshotErr != nil {
				return 70, snapshotErr
			}
			steeringSection = subjectObject(s["steering"])
			steeringPreview = &record.SteeringInput{Agent: o.Agent, Tier: "live", Prompts: snapshot.Prompts, Pools: snapshot.Pools, Spent: "0"}
			if snapshot.Frozen != nil {
				digest := snapshot.Frozen.Digest
				steeringPreview.FrozenBefore, steeringPreview.FrozenAfter = &digest, &digest
			}
			if o.Agent == "scripted" {
				steeringPreview.Tier = "scripted"
			}
			state, stateErr := snapshot.planInput()
			if stateErr != nil {
				return 70, stateErr
			}
			state.ClaudeCode = o.steeringPlan.ClaudeCode
			state.Agent, state.Script, state.Cap = o.steeringPlan.Agent, o.steeringPlan.Script, o.steeringPlan.Cap
			o.steeringPlan = state
			launches, e := trials.Launches(lock.Subject)
			if e != nil {
				return 70, e
			}
			tier := "live"
			if o.Agent == "scripted" {
				tier = "scripted"
			}
			for _, launch := range launches {
				if _, tombstoneErr := trials.ReadTombstone(lock.Subject, launch.Launch.Launch); tombstoneErr == nil {
					steeringDeleted = append(steeringDeleted, int(launch.Launch.Launch))
				} else if !errors.Is(tombstoneErr, os.ErrNotExist) {
					return 70, tombstoneErr
				}
				observation := launch.Observation
				if observation != nil && observation.Tier == tier && observation.PlanModel == subjectObject(s["steering"])["model"] && observation.CostReported != nil {
					o.steeringPlan.ReportedCosts = append(o.steeringPlan.ReportedCosts, *observation.CostReported)
				}
			}
		}
	}
	notRun := "not_run"
	result.Standing.Cause = &notRun
	launcher, launcherErr := os.Executable()
	if launcherErr != nil {
		return 70, launcherErr
	}
	launcher, launcherErr = physicalSubjectPath(launcher)
	if launcherErr != nil {
		return 70, launcherErr
	}
	if o.Mode == plan.LiveMode && o.RecordTo != "" {
		o.RecordTo, err = resolveRecordingTarget(o.RecordTo)
		if err != nil {
			return 2, failure(2, "QL24", "recording_location")
		}
	}
	planned := Planned{SteeringScript: o.steeringPlan.Script, RecordTo: o.RecordTo, MCPExecutable: in.MCPExecutable, SubjectFileDigest: fmt.Sprintf("%x", sha256.Sum256(data)), Plan: p, Subject: s, Binary: in.Binary, SeedDirectory: in.SeedDirectory, SubjectDirectory: in.SubjectDirectory, Executables: in.Executables, DeclaredFiles: in.DeclaredFiles, Host: hostValue, Launcher: launcher, Diagnostic: d.Stderr}
	buildSource := func() (observe.Source, func() error, error) {
		if d.Source == nil {
			return nil, nil, failure(70, "QE16", "source hook required")
		}
		return d.Source(planned, workspace)
	}
	request := "grade"
	if o.Anchor {
		request = "anchor"
	}
	scopes := strictjson.Array{}
	for _, scope := range o.Scope {
		scopes = append(scopes, scope)
	}
	required := strictjson.Array{}
	for _, ch := range p.Checks {
		required = append(required, plan.JudgeRequired(ch))
	}
	rawFacts, factsOK := s["facts"].(strictjson.Object)
	if !factsOK {
		return 70, failure(70, "QE16", "parsed subject facts lost")
	}
	facts := strictjson.Object{}
	for key, value := range rawFacts {
		if _, ok := value.(strictjson.Object); ok {
			facts[key] = nil
		} else {
			facts[key] = value
		}
	}
	tier := "live"
	if o.Scripted {
		tier = "scripted"
	}
	{
		pre := strictjson.Object{"request": request, "scope": scopes, "claimed_tier": tier, "subject_facts": facts, "markers": s["markers"], "required": required, "evidence": strictjson.Array{}, "baseline": baselineValue(chosen), "retired": retired, "accepted_regressions": accepted, "trials": strictjson.Array{}}
		preOutput, _, err := callJudge(d.Judge, strictjson.Write(pre))
		if err != nil {
			return 70, err
		}
		if preOutput["outcome"] == "rejected" {
			rule := stringValue(preOutput["rejected_by"])
			return precheck(rule, o.BaselineSet || o.Baseline != "" || o.Anchor && len(retired) > 0)
		}
	}
	if !o.Mode.IsLive() {
		if d.OfflineApproval == nil {
			return 70, failure(70, "QE26", "offline approval hook missing")
		}
		if err := d.OfflineApproval(planned); err != nil {
			var refusal *Error
			if errors.As(err, &refusal) && refusal.Code == 70 {
				return 70, err
			}
			if errors.As(err, &refusal) && refusal.Rule == "QE26" {
				result.Refusal = strictjson.Object{"rule": refusal.Rule, "cause": refusal.Cause}
			}
			return 2, err
		}
	}
	collectionFault := false
	liveHomeAction := ""
	offlineHomePath := ""
	var offlineHomeFacts OfflineHomeFacts
	var finishRecording func(strictjson.Object, strictjson.Object, bool)
	finish := func(checks []collect.Check, controls observe.Controls) (int, error) {
		if o.Mode == plan.ReplayMode {
			if err := replayMaskControls(checks, p, replaySet, in); err != nil {
				subjectObject(result.Live["summary"])["complete"] = false
				return 70, err
			}
		}
		if o.Mode.IsLive() {
			result.Live["causes"] = liveCheckCauses(checks)
		}
		hostValue.SubjectVariant, hostValue.ComputationVariant = controls.SubjectVariant, controls.ComputationVariant
		live := result.Live
		recovery := result.recovery
		result = Result{Rules: result.Rules, Offline: result.Offline, ForeignBaseline: result.ForeignBaseline, Listed: listedFacts(p, o.Mode, s, checks, d.Masker), Steering: result.Steering, recovery: recovery, Mode: gradeMode(o.Mode), Live: live, Host: hostValue, Standing: computeStanding(hostValue, controls)}
		if o.Mode.IsLive() {
			result.Standing.Standing = "none"
		}
		results := map[string]record.Resolution{}
		for _, ch := range checks {
			resolution, resolutionErr := checkResolution(ch, d.Masker)
			if resolutionErr != nil {
				return 70, resolutionErr
			}
			results[ch.Plan.ID] = resolution
		}
		markers, markersOK := s["markers"].(strictjson.Array)
		if !markersOK {
			return 70, failure(70, "QE16", "parsed subject shape lost")
		}
		if !o.Mode.IsLive() {
			statements := offlineStatements(offlineHomeFacts, checks)
			for i, v := range statements {
				text, ok := v.(string)
				if !ok {
					return 70, failure(70, "QE16", "offline statement is not text")
				}
				statements[i] = d.Masker.Mask(text)
			}
			result.Offline = emptyOffline()
			result.Offline["statements"] = statements
			compared := strictjson.Array{}
			for _, path := range offlineHomeFacts.Compared {
				compared = append(compared, d.Masker.Mask(path))
			}
			result.Offline["compared"] = compared
		}
		input, names, err := record.Build(record.Input{Mode: o.Mode, Plan: p, Results: results, Request: request, Scope: scopes, SubjectFacts: facts, Markers: markers, Scripted: o.Scripted, Masker: d.Masker})
		if err != nil {
			return 70, err
		}
		addScorecardDetails(names, checks, d.Masker)
		var steeringMember strictjson.Object
		if steeringRun != nil {
			part, partErr := steering.BuildJudgePart(steeringRun.Prompts, steeringRun.Pools, steeringRun.Tier)
			if partErr != nil {
				return 70, partErr
			}
			input["required"] = append(subjectArray(input["required"]), part.Required...)
			addPromptChecks(&p, part.Required)
			input["trials"] = part.Trials
			input["claimed_tier"] = part.ClaimedTier
			steeringRun.Kept = part.Kept
			steeringMember, err = record.Steering(*steeringRun)
			if err != nil {
				return 70, err
			}
		}
		input["baseline"], input["retired"], input["accepted_regressions"] = baselineValue(chosen), retired, accepted
		inputBytes := strictjson.Write(input)
		output, judgedCode, err := callJudge(d.Judge, inputBytes)
		if err != nil {
			return 70, err
		}
		result = Result{Rules: result.Rules, Offline: result.Offline, ForeignBaseline: result.ForeignBaseline, Listed: result.Listed, Steering: result.Steering, recovery: result.recovery, Mode: gradeMode(o.Mode), Live: live, Host: hostValue, Standing: computeStanding(hostValue, controls)}
		if o.Mode.IsLive() {
			result.Standing.Standing = "none"
		}
		result.WithdrawalNote = []string{}
		if chosen != nil && !o.Anchor && subjectObject(output["comparison"])["result"] != nil && subjectObject(output["comparison"])["result"] != "none" {
			result.BaselineStanding = baselineStanding(chosen)
			if d.WithdrawalNote != nil {
				result.WithdrawalNote = d.WithdrawalNote(chosen)
			}
		}
		if finishRecording != nil {
			complete := subjectObject(result.Live["summary"])["complete"] == true && !collectionFault && output["outcome"] != "rejected"
			finishRecording(input, result.Live, complete)
		}
		if id, ok := result.Live["grade_id"].(string); ok {
			result.GradeID = &id
		}
		if digest, ok := subjectObject(result.Live["summary"])["recording_digest"].(string); ok {
			result.RecordingDigest = &digest
		}
		liveJudgeCounts(planned.Plan, output, result.Live, checks)
		if !o.Mode.IsLive() {
			fillOffline(result.Offline, s, p.Checks, checks, output, d.Masker)
			if result.ForeignBaseline != "" {
				result.Offline["foreign_baseline"] = result.ForeignBaseline
			}
		}
		rejected := output["outcome"] == "rejected"
		code = judgedCode
		if rejected || collectionFault {
			code = 70
		}

		r := store.Record{Rules: result.Rules.Document(), Offline: result.Offline, Listed: result.Listed, Steering: steeringMember, Mode: result.Mode, Live: result.Live, Host: host, Standing: result.Standing.document(), SubjectFilePath: canonical, SubjectFileDigest: fmt.Sprintf("%x", sha256.Sum256(data)), Request: request, Scope: scopes, ExitCode: code, JudgeInput: input, JudgeOutput: output, JudgeRejected: rejected}
		if _, declared := s["seed"].(string); declared {
			digest, digestErr := plan.SeedDigest(in.Seed)
			if digestErr != nil {
				return 70, digestErr
			}
			r.SeedDigest = &digest
		}
		actions := actionContext(result, checks, controls)
		actions.HomePath = offlineHomePath
		r.NextActions, r.OfflineSettings, r.BookkeepingExcluded = record.Interim(s, output, d.Masker, actions)
		if o.Mode.IsLive() && liveHomeAction != "" {
			homeChanged := map[string]bool{}
			for _, ch := range checks {
				homeChanged[ch.Plan.ID] = ch.Result.Cause == "real_home_changed"
			}
			maskedAction := d.Masker.Mask(liveHomeAction)
			for _, v := range r.NextActions {
				action := subjectObject(v)
				if homeChanged[stringValue(action["check_id"])] {
					action["action"] = maskedAction
				}
			}
		}
		r.BinaryDigest = in.BinaryDigest

		displayPath := d.Masker.Mask(canonical)
		r.DisplaySubjectFilePath = &displayPath
		if !rejected {
			decided = r.Document()
			display = names
		}
		var prepared *store.PreparedBaseline
		var preparedDoc strictjson.Object
		var writeFaults []error
		fault := func(cause string, e error) {
			if e != nil {
				message := cause
				if cause != "record was not stored" {
					message += ": " + e.Error()
				}
				writeFaults = append(writeFaults, failure(70, "QE17", message))
				postJudgeFaults = append(postJudgeFaults, d.Masker.Mask(message))
			}
		}
		if !rejected {
			missing := missingIDs(chosen, p, s)
			if len(missing) > 0 {
				ids := strictjson.Array{}
				for _, m := range missing {
					ids = append(ids, m.id)
				}
				st, e := durableStore(d)
				var path string
				if e == nil {
					path, e = st.WriteMissing(canonical, ids)
				}
				fault("missing id list was not stored", e)
				for _, line := range missingNotes(missing, path) {
					notes = append(notes, d.Masker.Mask(line))
				}
				if o.JSON && path != "" {
					fault("missing id list diagnostic failed", writeMissingDiagnostic(d.Stderr, path))
				}
			}
			if o.Anchor && subjectObject(output["anchor"])["result"] == "anchored" && len(writeFaults) == 0 && (o.Mode != plan.ReplayMode || result.RecordingDigest != nil) {
				doc, e := buildBaseline(chosen, p, output, canonical, r.SubjectFileDigest, d.Now(), result)
				if e == nil {
					var st *store.Store
					st, e = durableStore(d)
					if e == nil {
						prepared, e = st.PrepareBaseline(canonical, strictjson.Write(doc))
					}
				}
				fault("baseline was not prepared", e)
				if e == nil {
					preparedDoc = doc
				}
			}
		}
		storeErr := persist(d, r)
		fault("record was not stored", storeErr)
		if storeErr == nil && prepared != nil && len(writeFaults) == 0 {
			var publishErr error
			baselineInUse, publishErr = prepared.Publish()
			fault("baseline publication failed", publishErr)
			if baselineInUse {
				result.BaselineStanding = baselineStanding(preparedDoc)
				if d.WithdrawalNote != nil {
					result.WithdrawalNote = d.WithdrawalNote(preparedDoc)
				}
			}
		}
		if len(writeFaults) > 0 {
			return 70, errors.Join(writeFaults...)
		}
		if rejected {
			rule := stringValue(output["rejected_by"])
			return 70, failure(70, rule, "judge rejected collected record")
		}
		return code, nil
	}
	if o.Mode.IsLive() {
		front := func(run func(LiveHomeGuard, map[string]throwaway.LiveCopy) (int, error)) (int, error) {
			if o.Mode == plan.ReplayMode {
				return replayFront(d, &result, workspace, in, replaySet, p, finish, run)
			}
			return liveFront(o, d, out, &result, workspace, in, p, data, bindings, run)
		}
		return front(func(guard LiveHomeGuard, copies map[string]throwaway.LiveCopy) (code int, err error) {
			planned.StatedPlan = result.statedPlan
			planned.LiveCopies = copies
			planned.LiveBinary = copies[planned.Binary.Path]
			if planned.MCPExecutable != nil {
				planned.LiveMCP = copies[planned.MCPExecutable.Path]
			}
			planned.LiveBindings = map[string]string{}
			for _, b := range bindings {
				planned.LiveBindings[b.Env] = b.Value
			}
			if d.LiveSource == nil {
				return 70, failure(70, "QE16", "live source hook required")
			}
			source, closer, e := d.LiveSource(planned, workspace, d.Masker)
			if recording, ok := source.(interface{ CloseRecording() error }); ok {
				closeRecording = recording.CloseRecording
			}
			if recorder, ok := source.(interface {
				FinishRecording(strictjson.Object, strictjson.Object, bool)
				GradeID() string
			}); ok {
				finishRecording = recorder.FinishRecording
				if id := recorder.GradeID(); id != "" {
					result.Live["grade_id"] = id
				}
			}
			refreshLiveSummary = func() error {
				if summary, ok := source.(interface{ LiveSummary() strictjson.Object }); ok {
					for k, v := range summary.LiveSummary() {
						subjectObject(result.Live["summary"])[k] = v
					}
					if faulty, ok := source.(interface{ LiveSummaryError() error }); ok {
						return faulty.LiveSummaryError()
					}
				}
				return nil
			}
			closeSource = closer
			var startupRelay interface{ RelayEnded() bool }
			if e != nil && (source == nil || !errors.As(e, &startupRelay) || !startupRelay.RelayEnded()) {
				stopStartupSource = true
				if o.Mode == plan.ReplayMode {
					refreshLiveSummary = nil
					result.Live = nil
				}
				var refusal *Error
				if errors.As(e, &refusal) {
					if refusal.Code == 2 && result.Live != nil {
						refreshLiveSummary = nil
						result.Live["grade_id"] = nil
						subjectObject(result.Live["summary"])["cost_report"] = nil
					}
					var sent interface{ IdentityCallSent() bool }
					if errors.As(e, &sent) && sent.IdentityCallSent() {
						subjectObject(result.Live["summary"])["cost_report"] = strictjson.Object{
							"calls":       strictjson.Array{strictjson.Object{"target": strictjson.Object{"engine": "identity_check"}, "calls": strictjson.Number("1"), "cost": "0"}},
							"total_calls": strictjson.Number("1"), "total_cost": "0", "overruns": strictjson.Array{}, "bypass_counted": false,
						}
					}
					return refusal.Code, e
				}
				return 70, e
			}
			if len(o.Scope) == 1 && o.Scope[0] == "steering" && d.SteeringRun != nil {
				if e != nil {
					return 70, e
				}
				collected, runErr := d.SteeringRun(planned, workspace, source, trials, canonical, result.recovery)
				steeringRun = &collected
				if closer != nil {
					closeErr := closeSafely(closer)
					closeSource = nil
					runErr = errors.Join(runErr, closeErr)
				}
				if refreshLiveSummary != nil {
					runErr = errors.Join(runErr, refreshLiveSummary())
					refreshLiveSummary = nil
				}
				result.Steering = SteeringReport(collected, false)
				if runErr != nil {
					return 70, runErr
				}
				if collected.Stop.Kind == "interrupt" || collected.FrozenAfter == nil {
					return 70, nil
				}
				judged, finishErr := finish(nil, observe.Controls{})
				return judged, finishErr
			}
			var checks []collect.Check
			collectErr := e
			e = nil
			if collectErr == nil {
				var wait func() error
				checks, wait, collectErr = gatherSignals(func(plan.Plan, observe.Source) ([]collect.Check, error) {
					return liveCollect(p, source, workspace, d, planned)
				}, p, nil, signals, d.CollectorWait)
				if wait != nil {
					waitCollector, interrupted = wait, true
					return 70, collectErr
				}
			}
			mixedSteering := slices.Contains(o.Scope, "steering") && d.SteeringRun != nil
			if mixedSteering && collectErr == nil {
				checkpoint, ok := source.(interface{ CloseConformance() error })
				if !ok {
					return 70, failure(70, "QE16", "conformance checkpoint required")
				}
				e = checkpoint.CloseConformance()
			} else if closer != nil {
				e = closeSafely(closer)
				closeSource = nil
			}
			if refreshLiveSummary != nil {
				if cause := refreshLiveSummary(); cause != nil {
					return 70, failure(70, "QE16", cause.Error())
				}
			}
			refreshLiveSummary = nil
			if o.Mode == plan.ReplayMode {
				subjectObject(result.Live["summary"])["recording_digest"] = replayDigest(replaySet)
			}
			endErr := errors.Join(collectErr, e)
			var relayEnd interface{ RelayEnded() bool }
			relayEnded := errors.As(endErr, &relayEnd) && relayEnd.RelayEnded()
			if endErr != nil && !relayEnded {
				subjectObject(result.Live["summary"])["complete"] = false
				_, guardErr := applyLiveHomeGuard(checks, guard, result.Live)
				return 70, errors.Join(endErr, guardErr)
			}
			controls, controlErr := source.Controls()
			if endErr != nil {
				collectionFault = true
				subjectObject(result.Live["summary"])["complete"] = false
				// QE16 is an engine fault; preserve completed checks for the scorecard.
				cause := ""
				if relayEnded {
					cause = "relay_fault"
					var named interface{ RelayCause() string }
					if errors.As(endErr, &named) {
						cause = named.RelayCause()
					}
				}
				checks = completeRelayEndChecks(p, checks, cause, controls)
				if relayEnded {
					if err := resolveEndedKeyLeak(checks, source, controls); err != nil {
						return 70, errors.Join(endErr, err)
					}
				}
			}
			if controlErr != nil {
				return 70, errors.Join(collectErr, e, controlErr)
			}
			var guardErr error
			liveHomeAction, guardErr = applyLiveHomeGuard(checks, guard, result.Live)
			if guardErr != nil {
				return 70, errors.Join(collectErr, e, guardErr)
			}
			if mixedSteering && endErr == nil {
				collected, runErr := d.SteeringRun(planned, workspace, source, trials, canonical, result.recovery)
				steeringRun = &collected
				if closer != nil {
					runErr = errors.Join(runErr, closeSafely(closer))
					closeSource = nil
				}
				result.Steering = SteeringReport(collected, false)
				if runErr != nil {
					return 70, runErr
				}
				if collected.Stop.Kind == "interrupt" || collected.FrozenAfter == nil {
					return 70, nil
				}
			}
			judged, finishErr := finish(checks, controls)
			if fault := errors.Join(collectErr, e, finishErr); fault != nil {
				return 70, fault
			}
			return judged, nil
		})
	}
	var source observe.Source
	var closer func() error
	source, closer, err = buildSource()
	if closer != nil {
		closeSource = closer
	}
	if err != nil {
		return 70, err
	}
	if traced, ok := source.(interface{ Required(any) error }); ok {
		if err := traced.Required(required); err != nil {
			return 70, err
		}
	}
	if d.Collect == nil {
		d.Collect = func(p plan.Plan, source observe.Source) ([]collect.Check, error) {
			return collect.Collect(p, source, collect.Options{Workspace: workspace, RunDirectory: workspace.Path(), CanaryDrawn: d.Masker.AddCanary, SeedDirectory: planned.SeedDirectory, PathCreated: d.PathCreated})
		}
	}
	tracked := &controlsSource{Source: source}
	refreshGate = func() {
		if controls, known := tracked.snapshot(); known {
			hostValue.SubjectVariant, hostValue.ComputationVariant = controls.SubjectVariant, controls.ComputationVariant
			result.Host = hostValue
			if !o.Mode.IsLive() {
				result.Standing = computeStanding(hostValue, controls)
			}
		}
	}
	checks, wait, collectErr := gatherSignals(d.Collect, p, tracked, signals, d.CollectorWait)
	waitCollector = wait
	interrupted = wait != nil
	err = collectErr
	if err != nil {
		return 70, err
	}
	controls, controlErr := source.Controls()
	if controlErr != nil {
		return 70, controlErr
	}
	if guarded, ok := source.(interface {
		OfflineHomeChanges() ([]string, OfflineHomeFacts, error)
	}); ok {
		paths, facts, guardErr := guarded.OfflineHomeChanges()
		if guardErr != nil {
			return 70, guardErr
		}
		offlineHomeFacts = facts
		_ = applyOfflineHomeGuard(checks, paths)
		if len(paths) > 0 {
			offlineHomePath = paths[0]
		}
	}
	return finish(checks, controls)
}

func closeSafely(close func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("trace close panic: %v", p)
		}
	}()
	return close()
}

func persist(d Dependencies, r store.Record) error {
	if d.Write != nil {
		return d.Write(r)
	}
	root, err := d.StoreRoot()
	if err != nil {
		return err
	}
	st, err := store.NewWithApprovalSweep(root, d.Now(), d.approvalNonce)
	if err != nil {
		return err
	}
	_, err = st.Write(r)
	return err
}

func precheck(rule string, userX11 bool) (int, error) {
	code, cause := 70, "engine"
	switch rule {
	case "X11":
		if userX11 {
			code, cause = 2, "user"
		}
	case "X1", "X4":
		code, cause = 2, "user"
	}
	return code, failure(code, "QE6", rule+": "+cause+" caused pre-check rejection")
}

func callJudge(fn func([]byte) ([]byte, int), input []byte) (strictjson.Object, int, error) {
	output, code, defect := judge.Safe(fn, input)
	if defect != nil {
		return nil, 70, failure(70, "QE16", defect.Error())
	}
	v, ok := strictjson.Read(output, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
	doc, object := v.(strictjson.Object)
	if !ok || !object {
		return nil, 70, failure(70, "QE16", "invalid judge output")
	}
	n, numeric := doc["exit_code"].(strictjson.Number)
	if !numeric || string(n) != strconv.Itoa(code) {
		return nil, 70, failure(70, "QE16", "judge exit code disagreement")
	}
	return doc, code, nil
}

// collectorEndedError preserves a collector fault while confirming that no
// collector remains to use the source or workspace during cleanup.
type collectorEndedError struct{ err error }

func (e *collectorEndedError) Error() string { return e.err.Error() }
func (e *collectorEndedError) Unwrap() error { return e.err }

func gatherSignals(fn func(plan.Plan, observe.Source) ([]collect.Check, error), p plan.Plan, source observe.Source, signals <-chan os.Signal, bound time.Duration) ([]collect.Check, func() error, error) {
	type result struct {
		checks []collect.Check
		err    error
	}
	done := make(chan result, 1)
	go func() {
		r := result{}
		defer func() {
			if v := recover(); v != nil {
				r.err = failure(70, "QE16", fmt.Sprintf("collector panic: %v", v))
			}
			done <- r
		}()
		r.checks, r.err = fn(p, source)
	}()
	select {
	case r := <-done:
		return r.checks, nil, r.err
	case sig := <-signals:
		return nil, func() error {
			timer := time.NewTimer(bound)
			defer timer.Stop()
			select {
			case r := <-done:
				if r.err != nil {
					return &collectorEndedError{r.err}
				}
				return nil
			case <-timer.C:
				return errors.New("collector did not stop after signal")
			}
		}, failure(70, "QE16", "interrupted by "+sig.String())
	}
}

func classify(err error) *Error {
	var fault *record.Fault
	if errors.As(err, &fault) {
		return failure(70, fault.Rule, "record cannot be built")
	}
	var pf *plan.Fault
	if errors.As(err, &pf) && (pf.Rule == "QE16" || pf.Rule == "QL21") {
		return failure(70, pf.Rule, pf.Cause)
	}
	var sourceFault interface{ RuleID() string }
	if errors.As(err, &sourceFault) {
		return failure(70, sourceFault.RuleID(), "engine source fault")
	}

	return failure(70, "QE16", err.Error())
}

// Escape is the sole terminal escaping path, independent of terminal detection.
func Escape(s string) string {
	var b strings.Builder
	for _, r := range s {
		if terminalUnsafe(r) {
			fmt.Fprintf(&b, "\\u{%04x}", r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func readFile(path string, open func(string) (io.ReadCloser, error)) ([]byte, error) {
	return readFileBound(path, open, 16<<20)
}

func readFileBound(path string, open func(string) (io.ReadCloser, error), limit int64) ([]byte, error) {
	f, err := open(path)
	if err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(io.LimitReader(f, limit+1))
	return data, errors.Join(readErr, f.Close())
}

func stringValue(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return s
}

type maskedError struct {
	err    error
	masker *record.Masker
}

func (e maskedError) Error() string      { return e.masker.Mask(e.err.Error()) }
func (e maskedError) MaskedText() string { return e.Error() }
func (e maskedError) Unwrap() error      { return e.err }
func subjectArray(v any) strictjson.Array {
	a, ok := v.(strictjson.Array)
	if !ok {
		return nil
	}
	return a
}
func subjectObject(v any) strictjson.Object {
	o, ok := v.(strictjson.Object)
	if !ok {
		return nil
	}
	return o
}

func terminalUnsafe(r rune) bool {
	return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '\u2028' || r == '\u2029' || r >= 0xe0000 && r <= 0xe007f
}

// terminalJSON preserves JSON values while spelling terminal controls as escapes.
func terminalJSON(raw []byte) []byte {
	var b strings.Builder
	for _, r := range string(raw) {
		if terminalUnsafe(r) && r >= 0x20 {
			if r > 0xffff {
				a, z := utf16.EncodeRune(r)
				fmt.Fprintf(&b, "\\u%04x\\u%04x", a, z)
			} else {
				fmt.Fprintf(&b, "\\u%04x", r)
			}
		} else {
			b.WriteRune(r)
		}
	}
	return []byte(b.String())
}

// controlsSource preserves the gate's completed facts on collection faults.
type controlsSource struct {
	observe.Source
	mu       sync.Mutex
	known    bool
	controls observe.Controls
}

func (s *controlsSource) Controls() (observe.Controls, error) {
	c, err := s.Source.Controls()
	if err == nil {
		s.mu.Lock()
		s.known, s.controls = true, c
		s.mu.Unlock()
	}
	return c, err
}
func (s *controlsSource) snapshot() (observe.Controls, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.controls, s.known
}

func (s *controlsSource) BeforeHome() error {
	if source, ok := s.Source.(interface{ BeforeHome() error }); ok {
		return source.BeforeHome()
	}
	return nil
}

func gradeMode(mode plan.Mode) string {
	if mode == "" {
		return "offline"
	}
	return string(mode)
}

func completeRelayEndChecks(p plan.Plan, checks []collect.Check, cause string, control observe.Controls) []collect.Check {
	found := map[string]bool{}
	var observed []observe.Invocation
	facts := decide.Evidence{Earlier: map[string]decide.Result{}, Membership: map[string]bool{}, Discovery: &decide.Discovery{}}
	fallback := decide.Result{Outcome: decide.NotObserved, Reason: "harness_fault", Cause: cause, Level: 8}
	for _, ch := range p.Checks {
		facts.Membership[ch.ID] = true
		// Unreached checks have no failed pre-end standing.
		facts.Earlier[ch.ID] = decide.Result{Outcome: "held"}
	}
	for _, book := range p.Runbooks {
		for _, step := range book.Steps {
			for _, id := range step.Outside {
				facts.Membership[id] = false
			}
		}
	}
	for _, ch := range checks {
		found[ch.Plan.ID] = true
		observed = append(observed, ch.Invocations...)
		facts.Captures = append(facts.Captures, ch.Captures...)
		facts.Earlier[ch.Plan.ID] = ch.Result
		if ch.BeforeOverride.Level != 0 {
			facts.Earlier[ch.Plan.ID] = ch.BeforeOverride
		}
		if ch.Discovery != nil {
			facts.Discovery = ch.Discovery
		}
	}
	pending := map[string]plan.Check{}
	for _, ch := range p.Checks {
		pending[ch.ID] = ch
	}
	resolved := map[string]collect.Check{}
	visiting := map[string]bool{}
	var resolve func(plan.Check)
	resolve = func(ch plan.Check) {
		if found[ch.ID] || visiting[ch.ID] {
			return
		}
		if _, ok := resolved[ch.ID]; ok {
			return
		}
		visiting[ch.ID] = true
		for _, v := range subjectArray(ch.Preimage["earlier"]) {
			if dep, ok := pending[stringValue(v)]; ok {
				resolve(dep)
			}
		}

		own := facts
		own.Invocations = nil
		for _, inv := range observed {
			for _, key := range ch.Keys {
				if reflect.DeepEqual(inv.Key, observe.Key(key)) {
					own.Invocations = append(own.Invocations, inv)
					break
				}
			}
		}
		result := decide.BeforeInvocationsWithEvidence(ch, control, own)
		if result.Level == 0 {
			result = fallback
		} else {
			facts.Earlier[ch.ID] = result
		}
		resolved[ch.ID] = collect.Check{Plan: ch, Result: result, Discovery: facts.Discovery}
	}
	for _, ch := range p.Checks {
		resolve(ch)
	}
	for _, ch := range p.Checks {
		if !found[ch.ID] {
			checks = append(checks, resolved[ch.ID])
		}
	}

	return checks
}

// isRefusalError reports whether err is a refusal of QL59's table: a
// classified *Error, or the QL21 fault a source hook returns for a changed
// copy. A joined error counts by its first member, where a refusal puts its own
// classified error ahead of the cause and a cleanup fault puts itself ahead of
// the refusal it follows.
func isRefusalError(err error) bool {
	for ; err != nil; err = unwrapFirst(err) {
		switch e := err.(type) {
		case *Error:
			return isLiveRefusal(e)
		case *plan.Fault:
			return e.Rule == "QL21" && e.Cause == "copy_changed"
		}
	}
	return false
}

func unwrapFirst(err error) error {
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		if members := j.Unwrap(); len(members) > 0 {
			return members[0]
		}
		return nil
	}
	return errors.Unwrap(err)
}

// isLiveRefusal restricts the report to the rejection points of QL59.
func isLiveRefusal(e *Error) bool {
	if e.Rule == "LS37" {
		return e.Code == 2 && (e.Cause == "model_unpriced" || e.Cause == "agent_policy_managed" || e.Cause == "agent_unavailable" || e.Cause == "agent_script_unreadable")
	}
	if !strings.HasPrefix(e.Rule, "QL") {
		return false
	}
	switch e.Cause {
	case "steering_cap_missing", "subject_locked", "unknown_mode", "mode_usage", "live_declarations_missing", "steering_declarations_missing", "key_missing",
		"credential_form_mismatch", "identity_check", "baseline_set_gone", "baseline_other_set",
		"recording_unreadable", "relay_unusable", "approval_declined", "approval_missing",
		"approval_mismatch", "nonce_unknown", "nonce_expired", "nonce_consumed", "copy_changed",
		"real_home_unreadable", "recording_location", "relay_bind":
		return true
	default:
		return false
	}
}
