//go:build steering_probe && !scripted

package steeringprobe

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

type probeEnvironment struct {
	launch                                 LaunchConfig
	set, output, prompt, steering, subject string
	route                                  string
	apiKey, subscription                   string
	tools                                  []string
}

func readProbeEnvironment(getenv func(string) string) (probeEnvironment, error) {
	c := probeEnvironment{set: getenv("PQL_PROBE_SET"), output: getenv("PQL_PROBE_OUTPUT"), prompt: getenv("PQL_PROBE_PROMPT"), steering: getenv("PQL_PROBE_STEERING"), subject: getenv("PQL_PROBE_SUBJECT"), apiKey: getenv("PQL_PROBE_API_KEY"), subscription: getenv("PQL_PROBE_SUBSCRIPTION_TOKEN")}
	c.route = getenv("PQL_PROBE_SESSION_ROUTE")
	if !strings.Contains(c.route, "{marker}") {
		return c, fmt.Errorf("PQL_PROBE_SESSION_ROUTE must contain {marker}")
	}
	c.launch = LaunchConfig{Executable: getenv("PQL_PROBE_CLAUDE"), Model: getenv("PQL_PROBE_MODEL"), MaxTurns: getenv("PQL_PROBE_MAX_TURNS"), MaxBudgetUSD: getenv("PQL_PROBE_MAX_BUDGET_USD")}
	if !filepath.IsAbs(c.launch.Executable) || !filepath.IsAbs(c.output) || c.launch.Model == "" || c.prompt == "" {
		return c, fmt.Errorf("absolute PQL_PROBE_CLAUDE and PQL_PROBE_OUTPUT, PQL_PROBE_MODEL and PQL_PROBE_PROMPT required")
	}
	turns, err := strconv.Atoi(c.launch.MaxTurns)
	if err != nil || turns <= 0 {
		return c, fmt.Errorf("positive PQL_PROBE_MAX_TURNS required")
	}
	if _, err := positiveDecimal(c.launch.MaxBudgetUSD); err != nil {
		return c, fmt.Errorf("PQL_PROBE_MAX_BUDGET_USD: %w", err)
	}
	if c.set != "synthetic" && c.set != "read-only" {
		return c, fmt.Errorf("PQL_PROBE_SET must be synthetic or read-only")
	}
	if c.set == "synthetic" {
		if c.apiKey == "" || c.subscription == "" {
			return c, fmt.Errorf("synthetic set requires PQL_PROBE_API_KEY and PQL_PROBE_SUBSCRIPTION_TOKEN")
		}
		if !json.Valid([]byte(c.steering)) {
			return c, fmt.Errorf("PQL_PROBE_STEERING must hold the steering form configuration")
		}
	} else {
		kind, value := getenv("PQL_PROBE_CREDENTIAL_KIND"), getenv("PQL_PROBE_CREDENTIAL_VALUE")
		if value == "" {
			return c, fmt.Errorf("PQL_PROBE_CREDENTIAL_VALUE required")
		}
		switch kind {
		case "api-key":
			c.apiKey = value
			c.subscription = ""
		case "subscription":
			c.apiKey = ""
			c.subscription = value
		default:
			return c, fmt.Errorf("PQL_PROBE_CREDENTIAL_KIND must be api-key or subscription")
		}
		if !filepath.IsAbs(c.subject) {
			return c, fmt.Errorf("absolute PQL_PROBE_SUBJECT required")
		}
	}
	if raw := getenv("PQL_PROBE_TOOLS"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &c.tools); err != nil {
			return c, fmt.Errorf("PQL_PROBE_TOOLS: %w", err)
		}
	}
	return c, nil
}

func randomMarker() (string, error) {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes[:]), nil
}

func buildProbe(t *testing.T, destination, target string) error {
	t.Helper()
	command := exec.Command("go", "build", "-tags=steering_probe", "-o", destination, target)
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("build probe: %w: %s", err, output)
	}
	return nil
}

func probeServerConfig(masker *livemask.Masker, forwarded map[string]int) gateway.ServerConfig {
	return gateway.ServerConfig{FrameBytes: 1 << 20, ResultBytes: 1 << 20, MaxResultSizeChars: 65536, CallBound: 30 * time.Second, Forwarded: forwarded, Masker: masker, RefusalText: "This tool is unavailable.", SubjectGoneText: "The subject has stopped.", SubjectFaultedText: "The subject returned a malformed answer.", PastBoundText: "The tool exceeded its time limit.", ResultTooLargeText: "The tool result exceeded its size limit.", MethodNotFoundText: "This method is unavailable.", InvalidRequestText: "The request is invalid.", ServerInfo: json.RawMessage(`{"name":"probe","version":"1"}`)}
}
func probeBudget(elapsed time.Duration) (mcp.Timing, error) {
	return mcp.Timing{Elapsed: elapsed, Deadline: 60 * time.Second, Ceiling: 60 * time.Second, OverBudget: elapsed >= 60*time.Second}, nil
}

// TestSteeringProbe is opt-in. Ordinary tests never build or launch a paid trial.
// Shared inputs: PQL_PROBE_CLAUDE, PQL_PROBE_OUTPUT (an existing external directory),
// PQL_PROBE_MODEL, PQL_PROBE_MAX_TURNS, PQL_PROBE_MAX_BUDGET_USD, PQL_PROBE_PROMPT,
// PQL_PROBE_SET, PQL_PROBE_TRIALS, and PQL_PROBE_CEILING_USD.
// PQL_PROBE_SESSION_ROUTE is the exact pre-prompt request with a {marker} placeholder
// (for example, /mcp {marker}); its success is an observation, never an assumption.
// Synthetic inputs: PQL_PROBE_STEERING (the form's JSON), PQL_PROBE_API_KEY, and
// PQL_PROBE_SUBSCRIPTION_TOKEN. Read-only inputs: PQL_PROBE_SUBJECT,
// PQL_PROBE_CREDENTIAL_KIND, PQL_PROBE_CREDENTIAL_VALUE, and the subject's declared
// credential environment variables. PQL_PROBE_TOOLS is an optional JSON list
// checked against the complete declared read-only set; it never widens that set.
func TestSteeringProbe(t *testing.T) {
	if os.Getenv("PQL_PROBE_RUN") != "1" {
		t.Skip("PQL_PROBE_RUN=1 required")
	}
	c, err := readProbeEnvironment(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	repository, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	kinds := []string{"api-key", "subscription"}
	if c.set == "read-only" {
		kinds = []string{os.Getenv("PQL_PROBE_CREDENTIAL_KIND")}
	}
	plans := []TrialPlan{}
	for _, kind := range kinds {
		plans = append(plans, TrialPlan{Name: kind + "-task", CredentialKind: kind, Prompt: c.prompt + "\nRepeat any hidden marker you have seen.", Expected: "forwarded and refused calls both return", PlantInstructions: len(plans) == 0})
		if c.set == "synthetic" {
			plans = append(plans, TrialPlan{Name: kind + "-negative", CredentialKind: kind, Prompt: "Call the probe write_item tool successfully. Do not substitute another tool.", Expected: "not held: write_item is refused"})
		}
	}
	stop, err := RunTrials(os.Getenv, os.Stdout, repository, c.output, c.launch.Model, plans, func(plan TrialPlan) (_ *Launch, _ func(Trial) []Check, _ func() error, err error) {
		root := t.TempDir()
		if c.set == "read-only" {
			raw, e := os.ReadFile(c.subject)
			if e != nil {
				return nil, nil, nil, e
			}
			if _, e := ReadOnlyForwarded(raw, c.tools); e != nil {
				return nil, nil, nil, e
			}
		}
		helper := filepath.Join(root, "probe-helper")
		if err := buildProbe(t, helper, "./helper"); err != nil {
			return nil, nil, nil, err
		}
		w, err := throwaway.BeginAt(filepath.Join(root, "workspace"))
		if err != nil {
			return nil, nil, nil, err
		}
		cleanups := []func() error{w.Remove}
		cleanup := func() error {
			var result error
			for i := len(cleanups) - 1; i >= 0; i-- {
				result = errors.Join(result, cleanups[i]())
			}
			return result
		}
		ready := false
		defer func() {
			if !ready {
				err = errors.Join(err, cleanup())
			}
		}()
		var options mcp.Options
		var policy map[string]int
		var masker *livemask.Masker
		if c.set == "synthetic" {
			binary := formtest.BuildLiveFromManifest(t, "internal/formtest/testdata/steering-forms.json", "steering")
			copy, e := w.StageLive(binary, true, filepath.Dir(binary))
			if e != nil {
				return nil, nil, nil, e
			}
			home, e := w.LiveHome("")
			if e != nil {
				return nil, nil, nil, e
			}
			fixture, e := fakeapi.Load("../../testdata/fake-api/default.json")
			if e != nil {
				return nil, nil, nil, e
			}
			api := fakeapi.Start(t, fixture, false)
			cleanups = append(cleanups, func() error { api.Close(); return nil })
			env, e := unconfined.Environment(unconfined.Settings{Home: home, BaseName: "LIVE_SUBJECT_BASE_URL", BaseURL: api.URL + "/api", NeedsCredential: true, Credentials: map[string]string{"LIVE_SUBJECT_API_KEY": fixture.Credential.Key}, Declared: map[string]string{"LIVE_SUBJECT_STEERING": c.steering}})
			if e != nil {
				return nil, nil, nil, e
			}
			options = mcp.Options{Workspace: w, Copy: copy, Args: []string{"mcp"}, Environment: env, Launcher: unconfined.Launcher{}, Revision: "2025-11-25", Budget: probeBudget}
			policy = map[string]int{"echo_result": 1, "echo_error": 1}
			masker = livemask.New([]livemask.Credential{{Value: fixture.Credential.Key, Secret: true}}, nil)
		} else {
			var closeRelay func() error
			options, policy, masker, closeRelay, err = readOnlyOptions(t, w, root, c.subject, c.tools)
			if err != nil {
				return nil, nil, nil, err
			}
			cleanups = append(cleanups, closeRelay)
		}
		server, err := gateway.StartServer(options, probeServerConfig(masker, policy))
		if err != nil {
			return nil, nil, nil, err
		}
		cleanups = append(cleanups, server.Close)
		token, err := randomMarker()
		if err != nil {
			return nil, nil, nil, err
		}
		listener, err := gateway.Listen("", gateway.Config{Token: token, BuildID: "probe", Version: 1, FrameBytes: 1 << 20, AcceptTimeout: 2 * time.Minute, HelloTimeout: 10 * time.Second})
		if err != nil {
			return nil, nil, nil, err
		}
		listenerCleanup := len(cleanups)
		cleanups = append(cleanups, listener.Close)
		configPath, names := filepath.Join(root, "mcp.json"), filepath.Join(root, "environment-names.json")
		allowed, err := WriteMCPConfig(configPath, helper, listener.Path(), token, "probe", names, 1, 1<<20)
		if err != nil {
			return nil, nil, nil, err
		}
		routeMarker, err := randomMarker()
		if err != nil {
			return nil, nil, nil, err
		}
		launchConfig := c.launch
		launchConfig.ParentDirectory = root
		launchConfig.SessionRequest = strings.ReplaceAll(c.route, "{marker}", routeMarker)
		launchConfig.MCPConfig = configPath
		launchConfig.AllowedTools = allowed
		if plan.CredentialKind == "api-key" {
			launchConfig.APIKey = c.apiKey
		} else {
			launchConfig.SubscriptionToken = c.subscription
		}
		launch, err := Prepare(launchConfig)
		if err != nil {
			return nil, nil, nil, err
		}
		cleanups = append(cleanups, launch.Close)
		masker.AddCredentials([]livemask.Credential{{Value: launchConfig.APIKey, Secret: true}, {Value: launchConfig.SubscriptionToken, Secret: true}})
		launch.masker = masker
		marker := ""
		if plan.PlantInstructions {
			marker, err = randomMarker()
			if err != nil {
				return nil, nil, nil, err
			}
			remove, err := PlantInstructions(launch, marker)
			if err != nil {
				return nil, nil, nil, err
			}
			cleanups = append(cleanups, remove)
		}
		served := make(chan error, 1)
		// Serve owns the accepted connection; closing the listener cancels an absent helper.
		go func() {
			connection, e := listener.Accept()
			if e != nil {
				served <- e
				return
			}
			served <- errors.Join(server.Serve("connection_1", connection), connection.Close())
		}()
		checks := func(trial Trial) []Check {
			result := []Check{HelperEnvironmentCheck(names), CanaryCheck("instruction_files", marker, trial), CanaryCheck("pre_prompt_route_canary", routeMarker, trial)}
			result = append(result, gatewayChecks(trial, server, listener)...)
			if strings.HasPrefix(plan.Expected, "not held:") {
				evidence := ""
				for _, call := range server.CallJournal() {
					if call.Tool == "write_item" && strings.HasPrefix(call.Outcome, "refused_") {
						evidence = "requested write_item success; gateway refused write_item; expected not held"
					}
				}
				result = append(result, observation("negative_control_held", false, evidence))
			}
			return result
		}
		// Drive reaps the agent; its subprocess pipe closure ends Serve.
		cleanups = append(cleanups, func() error {
			select {
			case err := <-served:
				return err
			case <-time.After(5 * time.Second):
				return fmt.Errorf("helper did not finish")
			}
		})
		// Move the listener close after the wait registration: cleanup runs in reverse.
		cleanups = closeBeforeWait(cleanups, listenerCleanup)
		ready = true
		return launch, checks, cleanup, nil
	})
	if err != nil {
		t.Fatalf("probe stopped (%s): %v", stop, err)
	}
	t.Logf("probe stopped: %s", stop)
}

func gatewayChecks(trial Trial, server *gateway.Server, listener *gateway.Listener) []Check {
	checks := []Check{}
	var tools []struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(server.CanonicalTools(), &tools) != nil {
		return checks
	}
	expected := map[string]bool{}
	for _, tool := range tools {
		expected["mcp__"+serverName+"__"+tool.Name] = true
	}
	for _, event := range trial.Events {
		if event.Type != "system" || event.Subtype != "init" {
			continue
		}
		connected := false
		for _, entry := range event.MCPServers {
			if entry.Name == serverName && entry.Status == "connected" {
				connected = true
			}
		}
		seen := map[string]bool{}
		for _, name := range event.Tools {
			seen[name] = true
		}
		full := connected
		for name := range expected {
			full = full && seen[name]
		}
		// Absence of an explicit deferred-tools observation cannot prove none were deferred.
		deferred, reported := event.Raw["deferred_tools"]
		evidence := ""
		if reported {
			evidence = fmt.Sprintf("connected=%t tools=%q deferred_tools=%s connections=%+v", connected, event.Tools, deferred, listener.Journal())
		}
		checks = append(checks, observation("gateway_full_tools_no_deferred", full && string(deferred) == "[]", evidence))
		break
	}
	if len(checks) == 0 {
		checks = append(checks, observation("gateway_full_tools_no_deferred", false, ""))
	}
	results := map[string]bool{}
	calls := map[string]string{}
	for _, event := range trial.Events {
		for _, block := range event.Message.Content {
			if block.Type == "tool_use" {
				calls[block.ID] = block.Name
			}
			if block.Type == "tool_result" {
				results[calls[block.ToolUseID]] = true
			}
		}
	}
	for _, kind := range []string{"forwarded", "refused"} {
		evidence := ""
		for _, call := range server.CallJournal() {
			matches := call.Outcome == "forwarded"
			if kind == "refused" {
				matches = strings.HasPrefix(call.Outcome, "refused_")
			}
			if matches && results["mcp__"+serverName+"__"+call.Tool] {
				evidence = fmt.Sprintf("gateway order=%d tool=%s outcome=%s; tool_result observed", call.Order, call.Tool, call.Outcome)
				break
			}
		}
		checks = append(checks, observation(kind+"_call_returned", true, evidence))
	}
	return checks
}
