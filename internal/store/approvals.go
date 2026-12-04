package store

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// ApprovalError is a QL27 refusal; callers must refuse before starting a process.
type ApprovalError struct{ Cause string }

func (e *ApprovalError) Error() string   { return "QL27: " + e.Cause }
func approvalRefusal(cause string) error { return &ApprovalError{cause} }

// Binding supplies one credential read once by the caller, in declaration order.
// Values are used in memory only and never serialized.
type Binding struct{ Env, Value string }

var noncePattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

func nonceName(nonce string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(nonce))) }
func (s *Store) approvalDirectory() (string, error) {
	if s == nil {
		return "", ErrRootRequired
	}
	dir := filepath.Join(s.root, "approvals")
	if err := privateDirectory(dir); err != nil {
		return "", err
	}
	return dir, nil
}
func (s *Store) replaceApproval(dir, name string, doc object) error {
	tmp, err := temporary(s.io, dir, strictjson.Write(doc))
	if err != nil {
		return err
	}
	if err = s.io.move(tmp, filepath.Join(dir, name)); err != nil {
		return err
	}
	return s.io.sync(dir)
}

// saltMAC is HMAC-SHA256 with QL27's fixed 32-byte salt. The block
// construction follows RFC 2104; using sha256 directly keeps the launcher's
// frozen dependency boundary unchanged.
func saltMAC(salt []byte, value string) string {
	inner, outer := make([]byte, 64), make([]byte, 64)
	for i := range inner {
		inner[i] = 0x36
		outer[i] = 0x5c
	}
	for i, b := range salt {
		inner[i] ^= b
		outer[i] ^= b
	}
	inner = append(inner, []byte(value)...)
	first := sha256.Sum256(inner)
	outer = append(outer, first[:]...)
	return fmt.Sprintf("%x", sha256.Sum256(outer))
}

// IssueApproval creates a cryptographic nonce and privately persists its plan
// binding. build receives the nonce so it can enter the canonical plan digest.
func (s *Store) IssueApproval(now time.Time, bindings []Binding, build func(string) (string, error)) (string, error) {
	dir, err := s.approvalDirectory()
	if err != nil {
		return "", err
	}
	random := make([]byte, 16)
	if _, err = rand.Read(random); err != nil {
		return "", err
	}
	nonce := hex.EncodeToString(random)
	digest, err := build(nonce)
	if err != nil {
		return "", err
	}
	if !hashPattern.MatchString(digest) {
		return "", errors.New("invalid plan digest")
	}
	salt := make([]byte, 32)
	if _, err = rand.Read(salt); err != nil {
		return "", err
	}
	bound := array{}
	for _, b := range bindings {
		if b.Value != "" {
			bound = append(bound, object{"env": b.Env, "hmac": saltMAC(salt, b.Value)})
		}
	}
	doc := object{"digest": digest, "issued": now.UTC().Format(time.RFC3339Nano), "salt": hex.EncodeToString(salt), "bindings": bound}
	if err = s.replaceApproval(dir, nonceName(nonce)+".pending", doc); err != nil {
		return "", err
	}
	return nonce, nil
}
func readApproval(path string) (object, error) {
	f, err := openStoredPrivate(path)
	if err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(io.LimitReader(f, 1<<20))
	if err = errors.Join(readErr, f.Close()); err != nil {
		return nil, err
	}
	v, ok := strictjson.Read(data, strictjson.Bounds{Bytes: 1 << 20, Depth: 16}, nil)
	doc, isObject := v.(object)
	if !ok || !isObject {
		return nil, errors.New("invalid approval file")
	}
	return doc, nil
}

// ConsumeApproval checks all bindings before its single competing rename.
// Exactly one caller can rename the pending name; all others are refused.
func (s *Store) ConsumeApproval(nonce, approved, planned string, now time.Time, bindings []Binding) error {
	if !noncePattern.MatchString(nonce) {
		return approvalRefusal("nonce_unknown")
	}
	dir, err := s.approvalDirectory()
	if err != nil {
		return err
	}
	name := nonceName(nonce)
	pending := filepath.Join(dir, name+".pending")
	doc, err := readApproval(pending)
	if errors.Is(err, os.ErrNotExist) {
		if _, e := readApproval(filepath.Join(dir, name+".consumed")); e == nil {
			return approvalRefusal("nonce_consumed")
		} else if !errors.Is(e, os.ErrNotExist) {
			return e
		}
		return approvalRefusal("nonce_unknown")
	}
	if err != nil {
		return err
	}
	issued, e := time.Parse(time.RFC3339Nano, stringField(doc["issued"]))
	if e != nil {
		return e
	}
	if !now.Before(issued.Add(24 * time.Hour)) {
		return approvalRefusal("nonce_expired")
	}
	if doc["digest"] != approved || approved != planned {
		return approvalRefusal("approval_mismatch")
	}
	salt, e := hex.DecodeString(stringField(doc["salt"]))
	if e != nil || len(salt) != 32 {
		return errors.New("invalid approval salt")
	}
	values := map[string]string{}
	for _, b := range bindings {
		values[b.Env] = b.Value
	}
	bound, ok := doc["bindings"].(array)
	if !ok {
		return errors.New("invalid approval bindings")
	}
	for _, v := range bound {
		b := obj(v)
		mac := saltMAC(salt, values[stringField(b["env"])])
		if mac != b["hmac"] {
			return approvalRefusal("approval_mismatch")
		}
	}
	if err = s.io.move(pending, filepath.Join(dir, name+".consumed")); err != nil {
		return approvalRefusal("nonce_consumed")
	}
	return s.replaceApproval(dir, name+".consumed", object{"digest": planned, "issued": doc["issued"], "consumed": now.UTC().Format(time.RFC3339Nano)})
}
func stringField(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return s
}

// SweepApprovals removes expired pending files and consumed files older than
// 24 hours. It never follows a link or reads any name outside the nonce format.
func (s *Store) SweepApprovals(now time.Time) error {
	if s == nil {
		return ErrRootRequired
	}
	dir := filepath.Join(s.root, "approvals")
	if err := readDirectory(dir); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		suffix := ".pending"
		field := "issued"
		if strings.HasSuffix(name, ".consumed") {
			suffix = ".consumed"
			field = "consumed"
		}
		if !strings.HasSuffix(name, suffix) || !hashPattern.MatchString(strings.TrimSuffix(name, suffix)) {
			continue
		}
		path := filepath.Join(dir, name)
		doc, e := readApproval(path)
		if e != nil {
			return e
		}
		stamp, e := time.Parse(time.RFC3339Nano, stringField(doc[field]))
		if e != nil {
			return e
		}
		expired := !now.Before(stamp.Add(24 * time.Hour))
		if field == "consumed" {
			expired = now.After(stamp.Add(24 * time.Hour))
		}
		if expired {
			if e = s.io.cleanup(path); e != nil {
				return e
			}
		}
	}
	return s.io.sync(dir)
}
