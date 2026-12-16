// Package gatewaywire carries a helper hello followed by opaque length-prefixed messages.
package gatewaywire

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"runtime/debug"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

var ErrFrameBound = errors.New("gateway frame exceeds bound")
var ErrHello = errors.New("invalid gateway hello")

// Hello identifies the trial, executable build, and wire protocol.
type Hello struct {
	Token   string `json:"token"`
	BuildID string `json:"build_id"`
	Version uint32 `json:"version"`
}

// ReadFrame reads exactly one frame without reading ahead.
func ReadFrame(r io.Reader, limit uint32) ([]byte, error) {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, err
	}
	size := binary.BigEndian.Uint32(header[:])
	if size > limit {
		return nil, ErrFrameBound
	}
	body := make([]byte, int(size))
	_, err := io.ReadFull(r, body)
	if err == io.EOF {
		err = io.ErrUnexpectedEOF
	}
	return body, err
}

// WriteFrame preserves the payload bytes. The caller serializes writes.
func WriteFrame(w io.Writer, body []byte, limit uint32) error {
	if uint64(len(body)) > uint64(limit) {
		return ErrFrameBound
	}
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(body)))
	for _, b := range [][]byte{header[:], body} {
		n, err := w.Write(b)
		if err != nil {
			return err
		}
		if n != len(b) {
			return io.ErrShortWrite
		}
	}
	return nil
}

// WriteHello writes the opening identity frame.
func WriteHello(w io.Writer, h Hello, limit uint32) error {
	body, err := json.Marshal(h)
	if err != nil {
		return err
	}
	return WriteFrame(w, body, limit)
}

// ReadHello rejects missing, duplicate, unknown, null, and incorrectly typed fields.
func ReadHello(r io.Reader, limit uint32) (Hello, error) {
	body, err := ReadFrame(r, limit)
	if err != nil {
		return Hello{}, err
	}
	value, ok := strictjson.Read(body, strictjson.Bounds{Bytes: len(body), Depth: 2, NumberChars: 10, ExponentDigits: 1}, nil)
	obj, object := value.(strictjson.Object)
	if !ok || !object || len(obj) != 3 {
		return Hello{}, ErrHello
	}
	_, tok := obj["token"].(string)
	_, bok := obj["build_id"].(string)
	_, vok := obj["version"].(strictjson.Number)
	if !tok || !bok || !vok {
		return Hello{}, ErrHello
	}
	var h Hello
	if err := json.Unmarshal(body, &h); err != nil {
		return Hello{}, ErrHello
	}
	return h, nil
}

// CopyFrames copies opaque messages until EOF between frames; partial frames fail.
func CopyFrames(w io.Writer, r io.Reader, limit uint32) error {
	for {
		body, err := ReadFrame(r, limit)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if err := WriteFrame(w, body, limit); err != nil {
			return err
		}
	}
}

// BuildIdentity identifies the module and build settings checked at the relay
// boundary. It is derived from executable metadata, never a helper argument.
func BuildIdentity(info *debug.BuildInfo) (string, error) {
	settings := map[string]string{}
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision", "vcs.modified", "-tags", "CGO_ENABLED", "GOOS", "GOARCH":
			settings[setting.Key] = setting.Value
		}
	}
	raw, err := json.Marshal(struct {
		Module   string            `json:"module"`
		Version  string            `json:"version"`
		Settings map[string]string `json:"settings"`
	}{info.Main.Path, info.Main.Version, settings})
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:]), nil
}
