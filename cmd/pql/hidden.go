package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"sort"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
)

const hiddenPrefix = "__pql_"

func hidden(args []string) (int, bool) {
	if len(args) == 0 || !strings.HasPrefix(args[0], hiddenPrefix) {
		return 0, false
	}
	if args[0] == "__pql_gateway" {
		if err := gatewayHelper(args[1:], os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "pql: gateway helper:", err)
			return exitSoftware, true
		}
		return 0, true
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
	if args[0] == hiddenPrefix+"privacy" {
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
	return exitUsage, true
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

// gatewayHelper bridges newline-delimited MCP messages to the parent's frames.
func gatewayHelper(args []string, input io.Reader, output io.Writer) (err error) {
	flags := flag.NewFlagSet("__pql_gateway", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	socket := flags.String("socket", "", "gateway socket")
	token := flags.String("token", "", "trial token")
	build := flags.String("build", "", "build identity")
	version := flags.Uint("version", 1, "wire version")
	bound := flags.Uint("frame-bytes", 1<<20, "message bound")
	names := new(string)
	if gatewayEnvironmentAudit {
		names = flags.String("environment-names", "", "environment name audit file")
	}
	credential := flags.String("credential-env", "", "declared Claude credential variable")
	if err := flags.Parse(args); err != nil {
		return err
	}
	for _, name := range []string{"CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", *credential} {
		if _, set := os.LookupEnv(name); name != "" && set {
			return errors.New("unexpected Claude credential variable in helper environment")
		}
	}
	if flags.NArg() != 0 || *socket == "" || *token == "" || *build == "" || *bound == 0 || uint64(*bound) > uint64(^uint32(0)) || uint64(*version) > uint64(^uint32(0)) {
		return errors.New("invalid gateway helper arguments")
	}
	if *names != "" {
		keys := []string{}
		for _, pair := range os.Environ() {
			key, _, _ := strings.Cut(pair, "=")
			keys = append(keys, key)
		}
		sort.Strings(keys)
		raw, err := json.Marshal(keys)
		if err != nil {
			return err
		}
		if err := os.WriteFile(*names, raw, 0600); err != nil {
			return err
		}
	}
	identity, err := steeringHelperIdentity()
	if err != nil {
		return err
	}
	connection, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: *socket, Net: "unix"})
	if err != nil {
		return err
	}
	received := make(chan error, 1)
	defer func() { err = errors.Join(err, connection.Close()) }()

	if err := gatewaywire.WriteHello(connection, gatewaywire.Hello{Token: *token, BuildID: identity, Version: uint32(*version)}, uint32(*bound)); err != nil {
		return err
	}
	sent := make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(input)
		scanner.Buffer(make([]byte, 4096), int(*bound)+1)
		for scanner.Scan() {
			if err := gatewaywire.WriteFrame(connection, scanner.Bytes(), uint32(*bound)); err != nil {
				sent <- err
				return
			}
		}
		sent <- errors.Join(scanner.Err(), connection.CloseWrite())
	}()
	go func() {
		for {
			message, err := gatewaywire.ReadFrame(connection, uint32(*bound))
			if err == io.EOF {
				received <- nil
				return
			}
			if err != nil {
				received <- err
				return
			}
			if _, err := fmt.Fprintln(output, string(message)); err != nil {
				received <- err
				return
			}
		}
	}()
	// Input EOF ends this process even when its stdout pipe is full.
	select {
	case err := <-sent:
		return err
	case err := <-received:
		return err
	}
}
