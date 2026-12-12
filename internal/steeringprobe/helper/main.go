//go:build steering_probe

// The helper bridges stdio JSON-RPC to one authenticated gateway connection.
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

func run() (err error) {
	socket := flag.String("socket", "", "gateway socket")
	token := flag.String("token", "", "trial token")
	build := flag.String("build", "", "probe build identity")
	version := flag.Uint("version", 1, "wire version")
	names := flag.String("environment-names", "", "environment name file")
	bound := flag.Uint("frame-bytes", 1<<20, "message bound")
	flag.Parse()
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
	connection, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: *socket, Net: "unix"})
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, connection.Close()) }()
	if err := gatewaywire.WriteHello(connection, gatewaywire.Hello{Token: *token, BuildID: *build, Version: uint32(*version)}, uint32(*bound)); err != nil {
		return err
	}
	sent := make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(os.Stdin)
		scanner.Buffer(make([]byte, 4096), int(*bound)+1)
		for scanner.Scan() {
			if err := gatewaywire.WriteFrame(connection, scanner.Bytes(), uint32(*bound)); err != nil {
				sent <- err
				return
			}
		}
		sent <- errors.Join(scanner.Err(), connection.CloseWrite())
	}()
	for {
		message, err := gatewaywire.ReadFrame(connection, uint32(*bound))
		if err == io.EOF {
			select {
			case err := <-sent:
				return err
			default:
				return nil
			}
		}
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintln(os.Stdout, string(message)); err != nil {
			return err
		}
	}
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
