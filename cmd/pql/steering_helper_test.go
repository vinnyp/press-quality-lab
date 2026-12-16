package main

import (
	"bufio"
	"bytes"
	"context"
	"debug/buildinfo"
	"errors"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
)

func TestGatewayHiddenHelper(t *testing.T) {
	binary := buildPQL(t)
	info, err := buildinfo.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := gatewaywire.BuildIdentity(info)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"clean", "blocked_output", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "SYNTHETIC_CLAUDE_CREDENTIAL"} {
		t.Run(name, func(t *testing.T) {
			credential := name != "clean" && name != "blocked_output"
			frameBytes := uint32(1024)
			if name == "blocked_output" {
				frameBytes = 2 << 20
			}
			listener, err := gateway.Listen("", gateway.Config{Token: "synthetic-token", BuildID: identity, Version: 1, FrameBytes: frameBytes, AcceptTimeout: time.Second, HelloTimeout: time.Second})
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := listener.Close(); err != nil {
					t.Error(err)
				}
			}()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			child := exec.CommandContext(ctx, binary, "__pql_gateway", "--socket", listener.Path(), "--token", "synthetic-token", "--build", "synthetic-build", "--frame-bytes", strconv.FormatUint(uint64(frameBytes), 10), "--credential-env", "SYNTHETIC_CLAUDE_CREDENTIAL")
			child.Env = []string{"PATH=/usr/bin:/bin"}
			if credential {
				child.Env = append(child.Env, name+"=")
			}
			input, err := child.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			output, err := child.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			var stdout string
			var stderr bytes.Buffer
			child.Stderr = &stderr
			if err := child.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				cancel()
				if child.ProcessState == nil {
					if err := child.Wait(); err != nil {
						var exit *exec.ExitError
						if !errors.As(err, &exit) {
							t.Error(err)
						}
					}
				}
			})
			if !credential {
				connection, err := listener.Accept()
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := connection.Close(); err != nil {
						t.Error(err)
					}
				})
				if err := connection.SetDeadline(time.Now().Add(time.Second)); err != nil {
					t.Fatal(err)
				}
				if _, err := io.WriteString(input, "{\"id\":1}\n"); err != nil {
					t.Fatal(err)
				}
				raw, err := gatewaywire.ReadFrame(connection, frameBytes)
				if err != nil {
					t.Fatal(err)
				}
				if string(raw) != `{"id":1}` {
					t.Fatalf("frame %s", raw)
				}
				message := []byte(`{"result":"ok"}`)
				if name == "blocked_output" {
					message = []byte(`{"result":"` + strings.Repeat("x", (2<<20)-1024) + `"}`)
				}
				if err := gatewaywire.WriteFrame(connection, message, frameBytes); err != nil {
					t.Fatal(err)
				}
				if name == "blocked_output" {
					prefix := make([]byte, len(`{"result":"`))
					if _, err := io.ReadFull(output, prefix); err != nil {
						t.Fatal(err)
					}
					if string(prefix) != `{"result":"` {
						t.Fatalf("output prefix %q", prefix)
					}
				} else {
					stdout, err = bufio.NewReader(output).ReadString('\n')
					if err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := input.Close(); err != nil {
				t.Fatal(err)
			}
			if credential {
				raw, err := io.ReadAll(output)
				if err != nil {
					t.Fatal(err)
				}
				stdout = string(raw)
			}
			err = child.Wait()
			if !credential {
				if err != nil || name == "clean" && stdout != "{\"result\":\"ok\"}\n" {
					t.Fatalf("helper: %v stdout=%q stderr=%q", err, stdout, stderr.String())
				}
			} else {
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != 70 || !strings.Contains(stderr.String(), "Claude credential variable in helper environment") || stdout != "" {
					t.Fatalf("credential refusal: %v stdout=%q stderr=%q", err, stdout, stderr.String())
				}
				_, acceptErr := listener.Accept()
				var launch *gateway.LaunchError
				if !errors.As(acceptErr, &launch) || launch.Step != "accept" {
					t.Fatalf("credential helper reached listener: %v", acceptErr)
				}
				if len(listener.Journal()) != 0 {
					t.Fatal("credential helper connected")
				}
			}
		})
	}
}

func TestGatewayHelperDispatch(t *testing.T) {
	// Calling dispatch directly also proves this command is consumed before Cobra.
	code, handled := hidden([]string{"__pql_gateway"})
	if !handled || code != 70 {
		t.Fatalf("dispatch: %d %v", code, handled)
	}
}
