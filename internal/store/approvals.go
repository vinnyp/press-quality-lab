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
	"syscall"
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

// NonceDigest hashes the lowercase hexadecimal ASCII nonce for filenames and records.
func NonceDigest(nonce string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(nonce))) }

func nonceName(nonce string) string { return NonceDigest(nonce) }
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
	tmp, err := temporaryPrefix(s.io, dir, ".approval-", strictjson.Write(doc))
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

var errApprovalShape = errors.New("invalid approval shape")
var errApprovalMode = errors.New("approval must be a regular file with mode 0600")

func readApproval(path string) (object, error) {
	doc, _, err := readApprovalEntry(path)
	return doc, err
}

// readApprovalEntry inspects and reads through the same no-follow descriptor.
func readApprovalEntry(path string) (object, os.FileInfo, error) {
	f, err := openStoredPrivate(path)
	if errors.Is(err, errStoredMode) {
		return nil, nil, errors.Join(errApprovalMode, err)
	}
	if err != nil {
		return nil, nil, err
	}
	info, statErr := f.Stat()
	if statErr != nil {
		return nil, nil, errors.Join(statErr, f.Close())
	}
	data, readErr := io.ReadAll(io.LimitReader(f, 1<<20))
	if err = errors.Join(statErr, readErr, f.Close()); err != nil {
		return nil, nil, err
	}
	v, ok := strictjson.Read(data, strictjson.Bounds{Bytes: 1 << 20, Depth: 16}, nil)
	doc, isObject := v.(object)
	if !ok || !isObject || !hashPattern.MatchString(stringField(doc["digest"])) {
		return nil, nil, fmt.Errorf("invalid approval file: %w", errApprovalShape)
	}
	if _, err := time.Parse(time.RFC3339Nano, stringField(doc["issued"])); err != nil {
		return nil, nil, fmt.Errorf("invalid approval issue time: %w", errApprovalShape)
	}
	if doc["salt"] != nil || doc["bindings"] != nil {
		salt, e := hex.DecodeString(stringField(doc["salt"]))
		bound, ok := doc["bindings"].(array)
		if e != nil || len(salt) != 32 || !ok {
			return nil, nil, fmt.Errorf("invalid approval binding material: %w", errApprovalShape)
		}
		for _, v := range bound {
			b := obj(v)
			if len(b) != 2 || stringField(b["env"]) == "" || !hashPattern.MatchString(stringField(b["hmac"])) {
				return nil, nil, fmt.Errorf("invalid approval binding: %w", errApprovalShape)
			}
		}
	}
	return doc, info, nil
}

// approvalUnknown distinguishes an absent or damaged approval from a store
// read failure, which the caller reports as an engine fault.
func approvalUnknown(err error) bool {
	return errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ELOOP) || errors.Is(err, errApprovalMode) || errors.Is(err, errApprovalShape)
}

// VerifyApproval checks an approval without consuming or rewriting it. Callers
// may check private copies and the real home before ConsumeApproval re-verifies.
func (s *Store) VerifyApproval(nonce, approved, planned string, now time.Time, bindings []Binding) error {
	_, _, err := s.verifyApproval(nonce, approved, planned, now, bindings)
	return err
}

func (s *Store) verifyApproval(nonce, approved, planned string, now time.Time, bindings []Binding) (object, string, error) {
	refuse := func(cause string) (object, string, error) { return nil, "", approvalRefusal(cause) }
	if approved != planned {
		return refuse("approval_mismatch")
	}
	if !noncePattern.MatchString(nonce) {
		return refuse("nonce_unknown")
	}
	if s == nil {
		return nil, "", ErrRootRequired
	}
	dir := filepath.Join(s.root, "approvals")
	if err := readDirectory(dir); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return refuse("nonce_unknown")
		}
		return nil, "", err
	}
	name := nonceName(nonce)
	doc, err := readApproval(filepath.Join(dir, name+".pending"))
	consumed := false
	if errors.Is(err, os.ErrNotExist) {
		doc, err = readApproval(filepath.Join(dir, name+".consumed"))
		consumed = true
	}
	if err != nil {
		if approvalUnknown(err) {
			return refuse("nonce_unknown")
		}
		return nil, "", err
	}
	if doc["digest"] != approved {
		return refuse("approval_mismatch")
	}
	// A completed consumption has already discarded its salt and bindings.
	// A rename interrupted before that rewrite still has them to verify.
	if !consumed || doc["salt"] != nil || doc["bindings"] != nil {
		salt, e := hex.DecodeString(stringField(doc["salt"]))
		bound, ok := doc["bindings"].(array)
		if e != nil || len(salt) != 32 || !ok {
			return refuse("nonce_unknown")
		}
		values := map[string]string{}
		for _, b := range bindings {
			values[b.Env] = b.Value
		}
		for _, v := range bound {
			b := obj(v)
			if b["env"] == nil || b["hmac"] == nil {
				return refuse("nonce_unknown")
			}
			if saltMAC(salt, values[stringField(b["env"])]) != b["hmac"] {
				return refuse("approval_mismatch")
			}
		}
	}
	issued, e := time.Parse(time.RFC3339Nano, stringField(doc["issued"]))
	if e != nil {
		return refuse("nonce_unknown")
	}
	if !consumed && !now.Before(issued.Add(24*time.Hour)) {
		return refuse("nonce_expired")
	}
	if consumed {
		return refuse("nonce_consumed")
	}
	return doc, dir, nil
}

// ConsumeApproval re-verifies, then competes for the single pending rename.
func (s *Store) ConsumeApproval(nonce, approved, planned string, now time.Time, bindings []Binding) error {
	doc, dir, err := s.verifyApproval(nonce, approved, planned, now, bindings)
	if err != nil {
		return err
	}
	name := nonceName(nonce)
	if err = s.io.move(filepath.Join(dir, name+".pending"), filepath.Join(dir, name+".consumed")); err != nil {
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
		doc, _, e := readApprovalEntry(path)
		if e != nil {
			continue
		}
		stamp, e := time.Parse(time.RFC3339Nano, stringField(doc[field]))
		if e != nil {
			if field != "consumed" {
				continue
			}
			stamp = now
		}
		expired := !now.Before(stamp.Add(24 * time.Hour))
		if field == "consumed" {
			expired = now.After(stamp.Add(24 * time.Hour))
		}
		if expired {
			if e = s.io.cleanup(path); e != nil {
				continue
			}
		} else if field == "consumed" && (doc["salt"] != nil || doc["bindings"] != nil || doc["consumed"] == nil) {
			if e = s.replaceApproval(dir, name, object{"digest": doc["digest"], "issued": doc["issued"], "consumed": stamp.UTC().Format(time.RFC3339Nano)}); e != nil {
				continue
			}
		}
	}
	return s.io.sync(dir)
}
