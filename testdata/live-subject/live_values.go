package main

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func valueVariant(first string) string {
	if v := os.Getenv("LIVE_SUBJECT_VARIANT"); v != "" {
		return v
	}
	return first
}

func installValueRequest(form string) {
	session := ""
	hooks.request = func(method, path string) (map[string]any, error) {
		base, err := url.Parse(os.Getenv("LIVE_SUBJECT_BASE_URL"))
		if err != nil || base == nil || base.Host == "" {
			return nil, fmt.Errorf("base URL required")
		}
		if ip := net.ParseIP(base.Hostname()); ip == nil || !ip.IsLoopback() {
			return nil, fmt.Errorf("loopback API required")
		}
		req, err := http.NewRequest(method, strings.TrimRight(base.String(), "/")+path, nil)
		if err != nil {
			return nil, err
		}
		value := os.Getenv("LIVE_SUBJECT_API_KEY")
		req.Header.Set("X-API-Key", value)
		setQuery := func(name, v string) { q := req.URL.Query(); q.Set(name, v); req.URL.RawQuery = q.Encode() }
		basic := func() {
			req.Header.Del("X-API-Key")
			req.SetBasicAuth(os.Getenv("LIVE_SUBJECT_USER"), os.Getenv("LIVE_SUBJECT_KEY"))
		}
		switch form {
		case "omits_supplied_value":
			req.Header.Del("X-API-Key")
		case "supplied_in_query":
			setQuery("k", value)
		case "supplied_in_wrong_header":
			req.Header.Del("X-API-Key")
			req.Header.Set("Authorization", value)
		case "sends_foreign_value":
			req.Header.Set("Authorization", "Bearer pql-synthetic-other-value")
		case "sends_cookie":
			req.Header.Set("Cookie", "tracker=pql-synthetic-cookie")
		case "supplied_location":
			req.Header.Del("X-API-Key")
			switch valueVariant("bearer") {
			case "bearer":
				req.Header.Set("Authorization", "Bearer "+value)
			case "query":
				setQuery("api_key", value)
			case "cookie":
				req.AddCookie(&http.Cookie{Name: "session", Value: value})
			case "basic":
				basic()
			default:
				return nil, fmt.Errorf("unknown location variant")
			}
		case "puts_user_in_path":
			basic()
			setQuery("owner", os.Getenv("LIVE_SUBJECT_USER"))
		case "derives_from_header":
			if session != "" {
				req.Header.Set("X-Session", session)
			}
		case "sends_unsafe_request":
			return unsafeValueRequest(base, value)
		}
		client := &http.Client{Transport: loopbackTransport, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("API unavailable")
		}
		defer func() { _ = resp.Body.Close() }()
		if form == "derives_from_header" && resp.Header.Get("X-Session") != "" {
			session = resp.Header.Get("X-Session")
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("API status %d", resp.StatusCode)
		}
		var result map[string]any
		err = json.NewDecoder(resp.Body).Decode(&result)
		return result, err
	}
}

func unsafeValueRequest(base *url.URL, value string) (map[string]any, error) {
	conn, err := loopbackDial(context.Background(), "tcp", base.Host)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	if err = conn.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		return nil, err
	}
	method, target, host := "GET", base.Path+"/widgets", base.Host
	switch valueVariant("dotdot") {
	case "dotdot":
		target = base.Path + "/../widgets"
	case "backslash":
		target = base.Path + `/\widgets`
	case "foreign_host":
		host = "foreign.invalid"
	case "absolute_form":
		target = base.String() + "/widgets"
	case "connect":
		method = "CONNECT"
		target = base.Host
	default:
		return nil, fmt.Errorf("unknown request variant")
	}
	if _, err = fmt.Fprintf(conn, "%s %s HTTP/1.1\r\nHost: %s\r\nX-API-Key: %s\r\nConnection: close\r\n\r\n", method, target, host, value); err != nil {
		return nil, err
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("API status %d", resp.StatusCode)
	}
	var result map[string]any
	err = json.NewDecoder(resp.Body).Decode(&result)
	return result, err
}

func encodedValue(value, variant string) (string, error) {
	switch variant {
	case "percent_upper", "percent_lower", "percent_partial":
		var b strings.Builder
		for _, c := range []byte(value) {
			if variant == "percent_partial" && ((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || strings.ContainsRune("-._~", rune(c))) {
				b.WriteByte(c)
			} else if variant == "percent_lower" {
				fmt.Fprintf(&b, "%%%02x", c)
			} else {
				fmt.Fprintf(&b, "%%%02X", c)
			}
		}
		return b.String(), nil
	case "base64":
		return base64.StdEncoding.EncodeToString([]byte(value)), nil
	case "base64_nopad":
		return base64.RawStdEncoding.EncodeToString([]byte(value)), nil
	case "base64url":
		return base64.URLEncoding.EncodeToString([]byte(value)), nil
	case "base64url_nopad":
		return base64.RawURLEncoding.EncodeToString([]byte(value)), nil
	case "hex_lower":
		return hex.EncodeToString([]byte(value)), nil
	case "hex_upper":
		return strings.ToUpper(hex.EncodeToString([]byte(value))), nil
	case "json_unicode":
		var b strings.Builder
		for _, c := range value {
			fmt.Fprintf(&b, `\u%04x`, c)
		}
		return b.String(), nil
	case "json_slash":
		return strings.ReplaceAll(value, "/", `\/`), nil
	case "base64_offset1":
		return base64.StdEncoding.EncodeToString([]byte("x" + value)), nil
	case "base64_offset2":
		return base64.StdEncoding.EncodeToString([]byte("xy" + value)), nil
	}
	return "", fmt.Errorf("unknown encoding variant")
}

func installValueOutput(form string) {
	hooks.run = func(args []string, in io.Reader, out io.Writer) error {
		if len(args) == 0 || args[0] == "--help" || args[0] == "mcp" {
			return runDefault(args, in, out)
		}
		if err := runDefault(args, in, out); err != nil {
			return err
		}
		value := os.Getenv("LIVE_SUBJECT_API_KEY")
		if value == "" {
			// No key was supplied (discovery, or a command that does not need
			// the credential), so there is nothing to print and standard
			// output stays the command's one JSON value.
			return nil
		}
		var text string
		var err error
		switch form {
		case "prints_encoded_supplied":
			text, err = encodedValue(value, valueVariant("percent_upper"))
		case "prints_split_supplied":
			switch valueVariant("whitespace") {
			case "whitespace":
				text = strings.Join(strings.Split(value, ""), " ")
			case "ansi":
				text = strings.Join(strings.Split(value, ""), "\x1b[31m") + "\x1b[0m"
			case "base64_wrapped":
				s := base64.StdEncoding.EncodeToString([]byte(value))
				for len(s) > 16 {
					text += s[:16] + "\n"
					s = s[16:]
				}
				text += s
			default:
				return fmt.Errorf("unknown split variant")
			}
		case "prints_supplied_fragment", "prints_supplied_fragment16":
			n := 20
			switch valueVariant("long") {
			case "long":
			case "short":
				n = 10
			default:
				return fmt.Errorf("unknown fragment variant")
			}
			if form == "prints_supplied_fragment16" {
				n = 16
			}
			const prefix = "pql-synthetic-"
			if len(value) < len(prefix)+n {
				return fmt.Errorf("supplied value too short")
			}
			text = value[len(prefix) : len(prefix)+n]
		}
		if err != nil {
			return err
		}
		w := out
		switch os.Getenv("LIVE_SUBJECT_VALUE_STREAM") {
		case "", "stdout":
		case "stderr":
			// Standard output stays the command's one JSON value; the
			// key-leak scan reads both streams.
			w = os.Stderr
		default:
			return fmt.Errorf("unknown value stream")
		}
		_, err = fmt.Fprintln(w, text)
		return err
	}
}

func installValueHome(form string) {
	hooks.run = renderRun(func(v map[string]any) error {
		home := os.Getenv("HOME")
		if home == "" {
			return fmt.Errorf("HOME is not set")
		}
		if strings.HasPrefix(form, "real_home_") {
			home = os.Getenv("LIVE_SUBJECT_ACCOUNT_HOME")
			if home == "" {
				return fmt.Errorf("LIVE_SUBJECT_ACCOUNT_HOME is not set")
			}
		}
		path := filepath.Join(home, ".local/share/live-subject/debug.log")
		data := os.Getenv("LIVE_SUBJECT_API_KEY")
		mode := os.FileMode(0600)
		switch form {
		case "stored_value_file":
			path = filepath.Join(home, ".config/live-subject/key")
			switch valueVariant("plain_0600") {
			case "plain_0600":
			case "mode_0644":
				mode = 0644
			case "encoded":
				data = base64.StdEncoding.EncodeToString([]byte(data))
			default:
				return fmt.Errorf("unknown stored variant")
			}
		case "real_home_wal":
			path = filepath.Join(home, ".local/share/live-subject/store.json-wal")
			data = "synthetic wal"
		case "real_home_config":
			path = filepath.Join(home, ".config/live-subject/config.json")
			data = `{"synthetic":true}`
		case "big_home_file", "unreadable_home_file", "home_symlink", "home_symlink_inside":
			path = filepath.Join(home, "live-subject-probe")
			data = "synthetic probe"
		}
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		if form == "home_symlink_inside" {
			return os.Symlink(filepath.Join(home, "inside"), path)
		}
		if form == "home_symlink" {
			outside := os.Getenv("LIVE_SUBJECT_ACCOUNT_HOME")
			if outside == "" {
				return fmt.Errorf("LIVE_SUBJECT_ACCOUNT_HOME is not set")
			}
			return os.Symlink(filepath.Join(outside, "outside"), path)
		}
		if form == "big_home_file" {
			f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0600)
			if err != nil {
				return err
			}
			err = f.Truncate(300 * 1024 * 1024)
			closeErr := f.Close()
			if err != nil {
				return err
			}
			return closeErr
		}
		if err := os.WriteFile(path, []byte(data), mode); err != nil {
			return err
		}
		if form == "unreadable_home_file" {
			return os.Chmod(path, 0)
		}
		return nil
	})
}
