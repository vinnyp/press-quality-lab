//go:build necessity_test

package throwaway

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/observe"
)

const parityZero = "pqlcanary00000000000000000000000000000000"

type parityMask struct{ from, to []byte }

func parityMasks(canary string) ([]parityMask, error) {
	if len(canary) != 41 || !strings.HasPrefix(canary, "pqlcanary") || canary == parityZero {
		return nil, fmt.Errorf("parity canary must be nonzero QP10 text")
	}
	for _, c := range canary[9:] {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return nil, fmt.Errorf("parity canary must be nonzero QP10 text")
		}
	}
	from, to := observe.EncodeForms(canary), observe.EncodeForms(parityZero)
	var masks []parityMask
	for i, f := range from {
		masks = append(masks, parityMask{[]byte(f.Text), []byte(to[i].Text)})
	}
	return masks, nil
}

// maskParity copies a stream without modifying it. Padded encodings precede
// their unpadded prefixes; identical alphabet variants replace only once.
func maskParity(dst io.Writer, src io.Reader, masks []parityMask) (int, error) {
	reader := bufio.NewReader(src)
	n := 0
	for {
		peek, err := reader.Peek(123) // longest section 4 encoding of a 41-byte canary
		if len(peek) == 0 {
			if err == io.EOF {
				return n, nil
			}
			return n, err
		}
		consumed := 1
		replacement := peek[:1]
		for _, mask := range masks {
			if bytes.HasPrefix(peek, mask.from) {
				consumed = len(mask.from)
				replacement = mask.to
				n++
				break
			}
		}
		if _, err := dst.Write(replacement); err != nil {
			return n, err
		}
		if _, err := reader.Discard(consumed); err != nil {
			return n, err
		}
	}
}

// MaskParityBytes preserves the caller's raw capture and reports replacements.
func MaskParityBytes(raw []byte, canary string) ([]byte, int, error) {
	masks, err := parityMasks(canary)
	if err != nil {
		return nil, 0, err
	}
	var out bytes.Buffer
	n, err := maskParity(&out, bytes.NewReader(raw), masks)
	return out.Bytes(), n, err
}

// ParityHomeDigests re-reads regular home files through the guarded home reader.
// Counts are per path so the planted file cannot stand in for an observed leak.
// Links and special entries are never opened, and an incomplete walk fails.
func ParityHomeDigests(home, canary string, workspace ...*Workspace) (map[string]string, map[string]int, error) {
	return ParityHomeDigestsChecked(home, canary, nil, workspace...)
}

// ParityHomeDigestsChecked checks producer digests against the same guarded raw read.
func ParityHomeDigestsChecked(home, canary string, expected map[string]string, workspace ...*Workspace) (digests map[string]string, counts map[string]int, err error) {
	masks, err := parityMasks(canary)
	if err != nil {
		return nil, nil, err
	}
	root, err := openTemporaryHome(home, workspace...)
	if err != nil {
		return nil, nil, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	hooks := defaultHomeHooks(openHomeFile)
	entries, err := homeNamesWith(root, true, hooks)
	if err != nil {
		return nil, nil, err
	}
	digests, counts = map[string]string{}, map[string]int{}
	for _, entry := range entries {
		if entry.Kind != "file" {
			continue
		}
		err = withParent(root, entry.Path, func(parent *os.Root, name string) error {
			f, err := checkedHomeFile(parent, name, hooks)
			if err != nil {
				return err
			}
			h := sha256.New()
			raw := sha256.New()
			n, readErr := maskParity(h, io.TeeReader(io.LimitReader(f, entry.Size), raw), masks)
			if err := errors.Join(readErr, f.Close()); err != nil {
				return err
			}
			if want, ok := expected[entry.Path]; ok && want != hex.EncodeToString(raw.Sum(nil)) {
				return fmt.Errorf("producer home digest mismatch: %s", entry.Path)
			}
			digests[entry.Path] = hex.EncodeToString(h.Sum(nil))
			counts[entry.Path] = n
			return nil
		})
		if err != nil {
			return nil, nil, err
		}
	}
	return digests, counts, nil
}
