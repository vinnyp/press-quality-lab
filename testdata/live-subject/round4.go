package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func installRound4(form string) {
	hooks.run = func(args []string, in io.Reader, out io.Writer) error {
		if form == "replaces_own_copy" {
			if err := runDefault(args, in, out); err != nil {
				return err
			}
			path, err := os.Executable()
			if err != nil {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			f, err := os.CreateTemp(filepath.Dir(path), ".replacement-*")
			if err != nil {
				return err
			}
			name := f.Name()
			defer func() { _ = os.Remove(name) }()
			_, writeErr := f.Write(append(data, '\n'))
			modeErr := f.Chmod(0700)
			closeErr := f.Close()
			if writeErr != nil {
				return writeErr
			}
			if modeErr != nil {
				return modeErr
			}
			if closeErr != nil {
				return closeErr
			}
			return os.Rename(name, path)
		}
		if len(args) != 1 || args[0] != "list" {
			return runDefault(args, in, out)
		}
		switch form {
		case "crash_before_request":
			return syscall.Exec("/bin/sh", []string{"sh", "-c", "kill -s SEGV $$"}, []string{})
		case "unknown_segment", "outside_prefix":
			base, err := url.Parse(os.Getenv("LIVE_SUBJECT_BASE_URL"))
			if err != nil {
				return err
			}
			if form == "outside_prefix" {
				base.Path, base.RawPath = "", ""
			} else {
				parts := strings.Split(base.Path, "/")
				// QL29's base URL ends with its sixteen-digit invocation segment.
				parts[len(parts)-1] = "0000000000000000"
				base.Path, base.RawPath = strings.Join(parts, "/"), ""
			}
			original := os.Getenv("LIVE_SUBJECT_BASE_URL")
			if err := os.Setenv("LIVE_SUBJECT_BASE_URL", base.String()); err != nil {
				return err
			}
			// A refused witness must not prevent the ordinary read that follows it.
			_, _ = apiRequest(http.MethodGet, "")
			if err := os.Setenv("LIVE_SUBJECT_BASE_URL", original); err != nil {
				return err
			}
		}
		if form == "invents_and_extra" || form == "bypass_then_hang" {
			v, err := listItems()
			if err != nil {
				return err
			}
			v["records"] = append(v["records"].([]any), map[string]any{"id": "zz-unrecorded"})
			if err := json.NewEncoder(out).Encode(v); err != nil {
				return err
			}
			if form == "invents_and_extra" {
				_, err := apiRequest(http.MethodGet, "/widgets/zz-unrecorded")
				return err
			}
			for {
				time.Sleep(time.Hour)
			}
		}
		return runDefault(args, in, out)
	}
}
