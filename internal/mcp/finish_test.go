package mcp

import (
	"bufio"
	"strings"
	"testing"
	"time"
)

// Preload a single reader fill so read ahead is deterministic, independent of
// scheduling the pipe writer. The following invocation owns the residue.
func TestReadAheadOwnership(t *testing.T) {
	for _, mode := range []string{"Buffered", "ExitDrain"} {
		t.Run(mode, func(t *testing.T) {
			first := `{"jsonrpc":"2.0","id":1,"result":{}}` + "\n"
			residue := "later fault\n"
			second := `{"jsonrpc":"2.0","id":2,"result":{}}` + "\n"
			c := wire(t, "2026-07-28", []wireStep{{"tools/call", "2026-07-28", ""}, {"tools/call", "2026-07-28", ""}})
			c.reader = bufio.NewReader(strings.NewReader(first + residue + second))
			if _, err := c.reader.Peek(len(first + residue + second)); err != nil {
				t.Fatal(err)
			}

			a, err := c.exchange("tools/call", map[string]any{}, time.Now(), c.options.Budget)
			if err != nil || string(a.Stdout) != first || a.Faulted {
				t.Fatalf("first %+v %v", a, err)
			}
			if mode == "ExitDrain" {
				// The nonblocking exit drain stores read ahead outside bufio.
				c.drainPending = []byte(residue + second)
				c.reader = bufio.NewReader(strings.NewReader(""))
			}

			b, err := c.exchange("tools/call", map[string]any{}, time.Now(), c.options.Budget)
			if err != nil || string(b.Stdout) != residue+second || !b.Faulted || string(b.FaultLine) != "later fault" || b.Kind != "result" {
				t.Fatalf("second %+v %v", b, err)
			}
		})
	}
}

func TestListingEvidence(t *testing.T) {
	for _, name := range []string{"CleanFinal", "FaultedFinal"} {
		t.Run(name, func(t *testing.T) {
			first := "first fault\n" + `{"jsonrpc":"2.0","id":1,"result":{"tools":[],"nextCursor":""}}`
			second := `{"jsonrpc":"2.0","id":2,"result":{"tools":[]}}`
			if name == "FaultedFinal" {
				second = "second fault\n" + second
			}
			c := wire(t, "2026-07-28", []wireStep{{"tools/list", "2026-07-28", first}, {"tools/list", "2026-07-28", second}})
			c.startClock = time.Now()
			c.startOutput = Answer{Stdout: []byte("opening\n"), InputRequired: true}
			_, a, err := c.List()
			if err != nil || !a.Faulted || string(a.FaultLine) != "first fault" || !a.InputRequired || a.Kind != "result" || string(a.Stdout) != "opening\n"+first+"\n"+second+"\n" {
				t.Fatalf("listing %+v %v", a, err)
			}
		})
	}
}
