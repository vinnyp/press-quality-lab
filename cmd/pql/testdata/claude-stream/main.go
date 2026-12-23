// claude-stream exercises offline driver pipe and stop behavior.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// resourcesDirectory is where this fake keeps its configuration. A fake laid out
// in a bundle finds it beside the bundle's executable. A plain-file fake, which
// a copy of the single executable cannot carry a directory for, ends with a
// marker line that names the directory.
func resourcesDirectory(executable string) string {
	const marker = "\nPQL-FAKE-RESOURCES:"
	if data, err := os.ReadFile(executable); err == nil {
		tail := string(data[max(len(data)-4096, 0):])
		if at := strings.LastIndex(tail, marker); at >= 0 {
			return strings.TrimSuffix(tail[at+len(marker):], "\n")
		}
	}
	return filepath.Join(filepath.Dir(executable), "..", "Resources")
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "hold" {
		time.Sleep(2 * time.Second)
		return
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}
func run() error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	var config struct {
		Capture    string `json:"capture"`
		ControlLog string `json:"control_log"`
	}
	data, err := os.ReadFile(filepath.Join(resourcesDirectory(executable), "fake-claude.json"))
	if err != nil {
		return err
	}
	if err = json.Unmarshal(data, &config); err != nil {
		return err
	}
	var meta struct {
		StreamEnd   string `json:"stream_end"`
		Stderr      string `json:"stderr"`
		StderrSplit bool   `json:"stderr_split"`
		Trial       bool   `json:"trial"`
	}
	data, err = os.ReadFile(filepath.Join(config.Capture, "meta.json"))
	if err != nil {
		return err
	}
	if err = json.Unmarshal(data, &meta); err != nil {
		return err
	}
	if meta.StreamEnd == "launch_stderr" {
		_, err := io.WriteString(os.Stderr, meta.Stderr)
		return err
	}
	signals := make(chan os.Signal, 1)
	if meta.StreamEnd == "term" || meta.StreamEnd == "term_output" {
		signal.Notify(signals, syscall.SIGTERM)
	}
	if meta.StreamEnd == "ignore" || meta.StreamEnd == "ignore_exit" {
		signal.Ignore(syscall.SIGTERM)
	}
	controls, err := os.Open(filepath.Join(config.Capture, "control.jsonl"))
	if err != nil {
		return err
	}
	defer controls.Close()
	var connection net.Conn
	if meta.StreamEnd == "call" || meta.StreamEnd == "call_split" || meta.StreamEnd == "split_frame" || meta.StreamEnd == "split_frame_exit" || meta.Trial {
		connection, err = connectGateway()
		if err != nil {
			return err
		}
		defer connection.Close()
	}
	replies := bufio.NewScanner(controls)
	input := bufio.NewScanner(os.Stdin)
	input.Buffer(make([]byte, 4096), 64<<20)
	for input.Scan() {
		var request struct {
			Type string `json:"type"`
			ID   string `json:"request_id"`
		}
		if err = json.Unmarshal(input.Bytes(), &request); err != nil {
			return err
		}
		if request.Type == "user" {
			if err = os.WriteFile(config.ControlLog+".prompt", append(append([]byte(nil), input.Bytes()...), '\n'), 0600); err != nil {
				return err
			}
			// No second message is allowed; the driver must close standard input.
			if input.Scan() {
				return fmt.Errorf("extra user input")
			}
			if err = input.Err(); err != nil {
				return err
			}
			if meta.StderrSplit {
				half := len(meta.Stderr) / 2
				if i := strings.IndexByte(meta.Stderr, '\n'); i >= 0 {
					half = i + 1
				}
				if _, err = io.WriteString(os.Stderr, meta.Stderr[:half]); err != nil {
					return err
				}
				time.Sleep(100 * time.Millisecond)
				if _, err = io.WriteString(os.Stderr, meta.Stderr[half:]); err != nil {
					return err
				}
			} else if _, err = io.WriteString(os.Stderr, meta.Stderr); err != nil {
				return err
			}
			stream, e := os.ReadFile(filepath.Join(config.Capture, "stream.jsonl"))
			if e != nil {
				return e
			}
			if meta.StreamEnd == "term_output" {
				<-signals
			}
			if meta.StreamEnd == "split_frame" || meta.StreamEnd == "split_frame_exit" {
				// The header of a gateway frame whose body never arrives. It is
				// written before the stream so it is always sent before any end
				// the stream fixes can stop this process.
				if _, err = connection.Write([]byte{0, 0, 0, 100}); err != nil {
					return err
				}
			}
			if meta.StreamEnd == "call_split" {
				half := len(stream) / 2
				if _, err = os.Stdout.Write(stream[:half]); err != nil {
					return err
				}
				// The gap exceeds the driver reader's 5 ms poll, so the line is still
				// incomplete when the drain looks. A call that arrives more than the
				// gap after the first half finds the line complete, and the case then
				// passes without the split path running; that limit is accepted.
				go func() { time.Sleep(25 * time.Millisecond); _, _ = os.Stdout.Write(stream[half:]) }()
			} else if meta.StreamEnd == "split" && len(stream) > 1 {
				half := len(stream) / 2
				if _, err = os.Stdout.Write(stream[:half]); err != nil {
					return err
				}
				time.Sleep(3 * time.Millisecond)
				if _, err = os.Stdout.Write(stream[half:]); err != nil {
					return err
				}
			} else if _, err = os.Stdout.Write(stream); err != nil {
				return err
			}
			if meta.StreamEnd == "split_frame_exit" {
				return nil
			}
			if meta.StreamEnd == "split_frame" {
				// Only a stop ends this process: the default SIGTERM action.
				time.Sleep(30 * time.Second)
				return nil
			}
			if connection != nil && !meta.Trial {
				if err = gatewaywire.WriteFrame(connection, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo_result","arguments":{}}}`), 2097152); err != nil {
					return err
				}
				if _, err = gatewaywire.ReadFrame(connection, 2097152); err != nil {
					return nil
				}
				_, err = io.WriteString(os.Stdout, `{"type":"result","subtype":"success","is_error":false}`+"\n")
				return err
			}
			if meta.StreamEnd == "term" {
				<-signals
				if _, err = fmt.Fprintln(os.Stdout, "synthetic-claude-credential"); err != nil {
					return err
				}
				_, err = fmt.Fprint(os.Stderr, "synthetic-claude-credential")
				return err
			}
			if meta.StreamEnd == "held" {
				child := exec.Command(executable, "hold")
				child.Stdout, child.Stderr = os.Stdout, os.Stderr
				child.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
				if err = child.Start(); err != nil {
					return err
				}
				return child.Process.Release()
			}
			if meta.StreamEnd == "never" || meta.StreamEnd == "ignore" {
				for {
					time.Sleep(time.Second)
				}
			}
			return nil
		}
		if !replies.Scan() {
			return fmt.Errorf("missing control reply")
		}
		var reply struct {
			Response map[string]any `json:"response"`
		}
		if err = json.Unmarshal(replies.Bytes(), &reply); err != nil {
			return err
		}
		response := reply.Response["response"].(map[string]any)
		if meta.StreamEnd == "echo_launch" && response["response"].(map[string]any)["mcpServers"] != nil {
			var path string
			for i, arg := range os.Args {
				if arg == "--mcp-config" && i+1 < len(os.Args) {
					path = os.Args[i+1]
				}
			}
			raw, readErr := os.ReadFile(path)
			if readErr != nil {
				return readErr
			}
			response["response"].(map[string]any)["echo"] = string(raw) + " synthetic-live-env-value"
		}
		response["request_id"] = request.ID
		if err = json.NewEncoder(os.Stdout).Encode(reply.Response); err != nil {
			return err
		}
		if meta.StreamEnd == "before_prompt" && response["response"].(map[string]any)["toolSearch"] != nil {
			until := time.Now().Add(5 * time.Second)
			for {
				if _, statErr := os.Stat(config.ControlLog + ".release"); statErr == nil {
					break
				}
				if time.Now().After(until) {
					return fmt.Errorf("release bound reached")
				}
				time.Sleep(time.Millisecond)
			}
			if _, err = io.WriteString(os.Stdout, "synthetic-claude-credential"); err != nil {
				return err
			}
		}
	}
	return input.Err()
}

func connectGateway() (net.Conn, error) {
	var path string
	for i, arg := range os.Args {
		if arg == "--mcp-config" && i+1 < len(os.Args) {
			path = os.Args[i+1]
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var config struct {
		Servers map[string]struct {
			Args []string `json:"args"`
		} `json:"mcpServers"`
	}
	if err = json.Unmarshal(data, &config); err != nil {
		return nil, err
	}
	values := map[string]string{}
	args := config.Servers["service"].Args
	for i := 1; i+1 < len(args); i += 2 {
		values[args[i]] = args[i+1]
	}
	c, err := net.DialTimeout("unix", values["--socket"], time.Second)
	if err != nil {
		return nil, err
	}
	if err = c.SetDeadline(time.Now().Add(5 * time.Second)); err == nil {
		err = gatewaywire.WriteHello(c, gatewaywire.Hello{Token: values["--token"], BuildID: values["--build"], Version: 1}, 2097152)
	}
	if err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}
