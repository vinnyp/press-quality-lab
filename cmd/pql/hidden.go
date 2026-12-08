package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/vinnyp/press-quality-lab/internal/confine"
)

func hidden(args []string) (int, bool) {
	if len(args) == 0 || !strings.HasPrefix(args[0], confine.HiddenPrefix) {
		return 0, false
	}
	// The live timing control runs without the offline launcher or protocol.
	if args[0] == "__pql_live_fast" {
		if len(args) != 1 {
			return exitUsage, true
		}
		return 0, true
	}
	// The release binary exposes its own privacy settings so process tests can
	// verify the protection applied at entry, before command dispatch.
	if args[0] == confine.HiddenPrefix+"privacy" {
		if len(args) != 1 {
			return exitUsage, true
		}
		report, err := credentialPrivacyReport()
		if err != nil {
			fmt.Fprintln(os.Stderr, "pql: credential privacy report:", err)
			return exitSoftware, true
		}
		if _, err := fmt.Fprint(os.Stdout, report); err != nil {
			return exitSoftware, true
		}
		return 0, true
	}
	if strings.TrimPrefix(args[0], confine.HiddenPrefix) == "census" {
		if len(args) != 2 || !confine.ValidCensusOperation(args[1]) {
			return exitUsage, true
		}
		return confine.CensusHidden(args[1]), true
	}
	if args[0] == confine.SelfTestMode {
		if len(args) != 4 {
			return exitUsage, true
		}
		return confine.SelfTestHidden(args[1], args[2], args[3]), true
	}
	if args[0] == confine.DecoyMode {
		if len(args) != 1 {
			return exitUsage, true
		}
		return confine.DecoyHidden(), true
	}
	if args[0] != confine.LauncherMode && args[0] != confine.FastMode {
		return exitUsage, true
	}
	n := 5
	if args[0] == confine.FastMode {
		n = 2
	}
	if len(args) != n {
		return exitUsage, true
	}
	marker, err := hex.DecodeString(args[1])
	if err != nil || len(marker) != 32 || strings.ToLower(args[1]) != args[1] {
		return exitUsage, true
	}
	var words, env []string
	if n == 5 {
		if !utf8.ValidString(args[3]) || !utf8.ValidString(args[4]) {
			return exitUsage, true
		}
		if err := json.Unmarshal([]byte(args[3]), &words); err != nil {
			return exitUsage, true
		}
		if err := json.Unmarshal([]byte(args[4]), &env); err != nil {
			return exitUsage, true
		}
		if _, err := confine.LauncherArgs(args[1], args[2], words, env); err != nil {
			return exitUsage, true
		}
	}
	return confine.Hidden(args[0], args[1], func() (string, []string, []string) {
		if n == 2 {
			return "", nil, nil
		}
		return args[2], words, env
	}), true
}

// Keep hidden dispatch ahead of Cobra and its error/diagnostic machinery.
func entry() int { return entryWithPrivacy(protectCredentials) }

func entryWithPrivacy(protect func() error) int {
	if err := protect(); err != nil {
		fmt.Fprintln(os.Stderr, "pql: credential process privacy:", err)
		return exitSoftware
	}
	if code, ok := hidden(os.Args[1:]); ok {
		return code
	}
	return run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
}
