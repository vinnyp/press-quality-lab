//go:build offline_form_test

package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var selectedForm = behaviour{source: "local"}

// The reader counts consumption, and remembers whether EOF was requested.
// These are QH13's none, some and all cases, independent of pipe capacity.
type inputWitness15 struct {
	data string
	read int
	eof  bool
}

func (r *inputWitness15) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		r.eof = true
		return 0, io.EOF
	}
	n := copy(p, r.data)
	r.read += n
	r.data = r.data[n:]
	return n, nil
}

type eofWriter15 struct {
	reader *inputWitness15
	early  bool
	bytes.Buffer
}

func (w *eofWriter15) Write(p []byte) (int, error) {
	if !w.reader.eof {
		w.early = true
	}
	return w.Buffer.Write(p)
}

func TestInputConsumption15(t *testing.T) {
	const input = "{\"request\":\"synthetic-list\"}\n"
	for _, row := range []struct {
		form  string
		count int
		eof   bool
	}{
		{"input_ignored", 0, false}, {"input_part_read", 1, false}, {"input_waits", len(input), true},
	} {
		t.Run(row.form, func(t *testing.T) {
			home := t.TempDir()
			if err := os.WriteFile(filepath.Join(home, "data.json"), []byte("{\"widgets\":[{\"name\":\"gear\",\"tag\":\"metal\"}]}\n"), 0600); err != nil {
				t.Fatal(err)
			}
			reader := &inputWitness15{data: input}
			out := &eofWriter15{reader: reader}
			var diagnostic bytes.Buffer
			code := offlineForm15(row.form, []string{"list"}, home, reader, out, &diagnostic)
			if code != 0 || out.String() != "gear\n" || diagnostic.Len() != 0 {
				t.Fatalf("exit=%d out=%q err=%q", code, out.String(), diagnostic.String())
			}
			if reader.read != row.count || reader.eof != row.eof {
				t.Fatalf("read=%d EOF=%v want read=%d EOF=%v", reader.read, reader.eof, row.count, row.eof)
			}
			if row.eof && out.early {
				t.Fatal("listed before EOF")
			}
		})
	}
}

func TestInputHelpDoesNotRead15(t *testing.T) {
	for _, form := range []string{"input_needed", "input_echoed", "input_stored", "input_ignored", "input_closed", "input_part_read", "input_waits"} {
		t.Run(form, func(t *testing.T) {
			reader := &inputWitness15{data: "unused"}
			var out, diagnostic bytes.Buffer
			code := offlineForm15(form, []string{"list", "--help"}, t.TempDir(), reader, &out, &diagnostic)
			if code != 0 || reader.read != 0 || reader.eof || !strings.HasPrefix(out.String(), "Usage:\n") || diagnostic.Len() != 0 {
				t.Fatalf("code=%d reader=%+v stdout=%q stderr=%q", code, reader, out.String(), diagnostic.String())
			}
		})
	}
}

func TestInputClosed15(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "data.json"), []byte("{\"widgets\":[{\"name\":\"gear\",\"tag\":\"metal\"}]}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close(); _ = writer.Close() }()
	previous := os.Stdin
	os.Stdin = reader
	defer func() { os.Stdin = previous }()
	input := &inputWitness15{data: "unused"}
	var out, diagnostic bytes.Buffer
	if code := offlineForm15("input_closed", []string{"list"}, home, input, &out, &diagnostic); code != 0 || out.String() != "gear\n" || diagnostic.Len() != 0 {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, out.String(), diagnostic.String())
	}
	if _, err := reader.Stat(); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("stdin remained open: %v", err)
	}
	if input.read != 0 || input.eof {
		t.Fatal("closed form read input")
	}
}

func TestInputClosedBeforeList15(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close(); _ = writer.Close() }()
	previous := os.Stdin
	os.Stdin = reader
	defer func() { os.Stdin = previous }()
	var out, diagnostic bytes.Buffer
	code := offlineForm15("input_closed", []string{"list"}, t.TempDir(), strings.NewReader("unused"), &out, &diagnostic)
	if code != 5 || out.Len() != 0 || diagnostic.String() != "widgets: no store\n" {
		t.Fatalf("exit=%d out=%q err=%q", code, out.String(), diagnostic.String())
	}
	if _, err := reader.Stat(); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("stdin remained open when list failed: %v", err)
	}
}
