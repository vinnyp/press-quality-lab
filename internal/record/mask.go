package record

import (
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"io"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

// Form names one row of credit-and-routes section 4.
type Form = observe.Form

// EncodeForms shares the collection encoder without a second reading path.
func EncodeForms(value string) []Form { return observe.EncodeForms(value) }

type replacement struct {
	from, to string
	canary   bool
}

// Masker can learn invocation canaries while its writers remain installed.
// It never changes its caller's raw evidence.
type Masker struct {
	live       *livemask.Masker
	claude     *livemask.Masker
	mu         sync.RWMutex
	forms      []replacement
	index      [256][]replacement
	writers    []*MaskingWriter
	comparison func()
}

func NewMasker(canaries, declared []string) *Masker {
	m := &Masker{}
	for _, v := range canaries {
		m.AddCanary(v)
	}
	for _, v := range declared {
		m.AddDeclared(v)
	}
	return m
}
func (m *Masker) add(value string, canary bool) {
	if value == "" {
		return
	}
	forms := EncodeForms(value)
	zero := EncodeForms("pqlcanary" + strings.Repeat("0", 32))
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, f := range forms {
		to := strings.Repeat("*", utf8.RuneCountInString(f.Text))
		if canary {
			to = zero[i].Text
		}
		m.forms = append(m.forms, replacement{f.Text, to, canary})
	}
	sort.SliceStable(m.forms, func(i, j int) bool { return len(m.forms[i].from) > len(m.forms[j].from) })
	m.index = [256][]replacement{}
	for _, r := range m.forms {
		m.index[r.from[0]] = append(m.index[r.from[0]], r)
	}
}
func (m *Masker) AddCanary(value string) {
	if live := m.Live(); live != nil {
		live.AddValue(value)
		return
	}
	m.add(value, true)
}

// AddCredential registers a live credential at any length. AddDeclared keeps
// the offline declared-environment threshold.
func (m *Masker) AddCredential(value string) {
	if live := m.Live(); live != nil {
		live.AddValue(value)
		return
	}
	m.add(value, false)
}
func (m *Masker) AddDeclared(value string) {
	if len(value) >= 8 {
		m.AddCredential(value)
	}
}

// coverage finds matches in start order and merges declared intervals once.
// Previously covered tail bytes survive when a match starts in an earlier write.
func (m *Masker) coverage(s string, covered, replacementBytes []byte, final bool) (int, []byte, []byte) {
	if m == nil {
		return len(s), make([]byte, len(s)), make([]byte, len(s))
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	covered = append(covered, make([]byte, len(s)-len(covered))...)
	replacementBytes = append(replacementBytes, make([]byte, len(s)-len(replacementBytes))...)
	type interval struct {
		start, end int
		r          replacement
	}
	matches := []interval{}
	end := len(s)
	for i := 0; i < len(s); i++ {
		for _, r := range m.index[s[i]] {
			if m.comparison != nil {
				m.comparison()
			}
			if strings.HasPrefix(s[i:], r.from) {
				matches = append(matches, interval{i, i + len(r.from), r})
			} else if !final && len(s)-i < len(r.from) && strings.HasPrefix(r.from, s[i:]) {
				end = min(end, i)
			}
		}
	}
	mark := func(start, stop int) {
		for j := start; j < stop; j++ {
			if covered[j] != 2 {
				covered[j] = 1
				if utf8.RuneStart(s[j]) {
					replacementBytes[j] = '*'
				}
			}
		}
	}
	shapeSpans, _ := livemask.ArtifactSpans(s)
	for _, span := range shapeSpans {
		mark(span.Start, span.End)
	}
	if !final {
		end = min(end, livemask.ArtifactTail(s))
	}
	start, stop := -1, 0
	for _, match := range matches {
		if match.r.canary {
			continue
		}
		if start < 0 {
			start, stop = match.start, match.end
		} else if match.start <= stop {
			stop = max(stop, match.end)
		} else {
			mark(start, stop)
			start, stop = match.start, match.end
		}
	}
	if start >= 0 {
		mark(start, stop)
	}
	for _, match := range matches {
		if !match.r.canary {
			continue
		}
		for j := match.start; j < match.end; j++ {
			if covered[j] != 2 {
				covered[j] = 2
				replacementBytes[j] = match.r.to[j-match.start]
			}
		}
	}
	return end, covered, replacementBytes
}
func coveredText(s string, covered, replacementBytes []byte) string {
	var out strings.Builder
	for i := range len(s) {
		if covered[i] == 0 {
			out.WriteByte(s[i])
		} else if replacementBytes[i] != 0 {
			out.WriteByte(replacementBytes[i])
		}
	}
	return out.String()
}

// SetLive selects QL23 masking for all consumers, including installed writers.
func (m *Masker) SetLive(live *livemask.Masker) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.live = live
}

// Live returns the grade's shared live masker for relay learning.
func (m *Masker) Live() *livemask.Masker {
	if m == nil {
		return nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.live
}

// transform masks a complete value or the safe prefix of a recorded head.
func (m *Masker) transform(s string, final bool) (string, string) {
	if live := m.Live(); live != nil {
		out, _ := livemask.MaskArtifact(s, live, m.ClaudeCredential())
		return out, ""
	}
	end, covered, replacementBytes := m.coverage(s, nil, nil, final)
	// A cut head has no continuation to inspect. Keep already masked bytes,
	// even when a partial periodic match starts inside the covered run.
	for end < len(s) && covered[end] != 0 {
		end++
	}
	out, _ := livemask.MaskArtifact(coveredText(s[:end], covered, replacementBytes), m.ClaudeCredential())
	return out, s[end:]
}

// Mask also accepts complete structured artifacts from the command report funnel.
// Decode them before masking so escaped strings and numeric credentials remain JSON.
func (m *Masker) Mask(s string) string {
	trimmed := strings.TrimSpace(s)
	if m.ClaudeCredential() != nil && len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
		parsed, ok := strictjson.Read([]byte(s), strictjson.Bounds{Bytes: len(s), Depth: len(s) + 1, NumberChars: len(s), ExponentDigits: len(s)}, nil)
		if ok {
			changed := false
			mask := func(raw string) string { out, _ := m.transform(raw, true); changed = changed || out != raw; return out }
			var walk func(any) any
			walk = func(v any) any {
				switch x := v.(type) {
				case string:
					return mask(x)
				case strictjson.Number:
					out := mask(string(x))
					if out != string(x) {
						return out
					}
					return x
				case strictjson.Array:
					for i := range x {
						x[i] = walk(x[i])
					}
					return x
				case strictjson.Object:
					keys := make([]string, 0, len(x))
					for k := range x {
						keys = append(keys, k)
					}
					sort.Strings(keys)
					out := strictjson.Object{}
					for _, k := range keys {
						out[mask(k)] = walk(x[k])
					}
					return out
				default:
					return v
				}
			}
			parsed = walk(parsed)
			if changed {
				out := string(strictjson.AppendValue(nil, parsed))
				if strings.HasSuffix(s, "\n") {
					out += "\n"
				}
				return out
			}
			return s
		}
	}
	out, _ := m.transform(s, true)
	return out
}

// MaskingWriter retains trailing context across write boundaries.
// A caller must flush at the process's exit funnel.
type MaskingWriter struct {
	mu               sync.Mutex
	masker           *Masker
	out              io.Writer
	pending          string
	livePending      []byte
	covered          []byte
	replacementBytes []byte
	err              error
}

func (m *Masker) Writer(out io.Writer) *MaskingWriter {
	if existing, ok := out.(*MaskingWriter); ok && existing.masker == m {
		return existing
	}
	w := &MaskingWriter{masker: m, out: out}
	if m != nil {
		m.mu.Lock()
		m.writers = append(m.writers, w)
		m.mu.Unlock()
	}
	return w
}
func (w *MaskingWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.err != nil {
		return 0, w.err
	}
	if live, ok := w.masker.writerMasker(); ok {
		if w.pending != "" {
			w.livePending = append([]byte(w.pending), w.livePending...)
			w.pending = ""
		}
		w.livePending = append(w.livePending, p...)
		w.err = w.writeLive(live, false)
		if w.err != nil {
			return 0, w.err
		}
		return len(p), nil
	}

	s := w.pending + string(p)
	end, covered, replacementBytes := w.masker.coverage(s, w.covered, w.replacementBytes, false)
	text := coveredText(s[:end], covered, replacementBytes)
	w.pending = s[end:]
	w.covered = append([]byte(nil), covered[end:]...)
	w.replacementBytes = append([]byte(nil), replacementBytes[end:]...)
	w.err = writeAll(w.out, text)
	if w.err != nil {
		return 0, w.err
	}
	return len(p), nil
}
func (w *MaskingWriter) Flush() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.err != nil {
		return w.err
	}
	if live, ok := w.masker.writerMasker(); ok {
		if w.pending != "" {
			w.livePending = append([]byte(w.pending), w.livePending...)
			w.pending = ""
		}
		w.err = w.writeLive(live, true)
		return w.err
	}

	_, covered, replacementBytes := w.masker.coverage(w.pending, w.covered, w.replacementBytes, true)
	w.err = writeAll(w.out, coveredText(w.pending, covered, replacementBytes))
	w.covered = nil
	w.replacementBytes = nil
	w.pending = ""
	return w.err
}
func writeAll(w io.Writer, s string) error {
	if s == "" {
		return nil
	}
	n, err := io.WriteString(w, s)
	if err == nil && n != len(s) {
		return io.ErrShortWrite
	}
	return err
}

// RawWriter returns the destination for already masked structured documents.
func RawWriter(w io.Writer) io.Writer {
	for {
		masked, ok := w.(*MaskingWriter)
		if !ok {
			return w
		}
		if err := masked.Flush(); err != nil {
			return failedWriter{err}
		}
		w = masked.out
	}
}

type failedWriter struct{ err error }

func (w failedWriter) Write([]byte) (int, error) { return 0, w.err }

// FlushWriters refreshes safe stream prefixes after relay learning. Errors
// remain on each writer for its next Write or final Flush, outside the relay.
func (m *Masker) FlushWriters() {
	if m == nil {
		return
	}
	m.mu.RLock()
	writers := append([]*MaskingWriter(nil), m.writers...)
	m.mu.RUnlock()
	for _, w := range writers {
		w.mu.Lock()
		if w.err == nil {
			if live, ok := w.masker.writerMasker(); ok {
				w.err = w.writeLive(live, false)
			}
		}
		w.mu.Unlock()
	}
}

func (w *MaskingWriter) writeLive(live *livemask.Masker, final bool) error {
	if len(w.livePending) == 0 {
		return nil
	}
	text := string(w.livePending)
	spans, longest := livemask.ArtifactSpans(text, live, w.masker.ClaudeCredential())
	if live == nil {
		_, covered, replacements := w.masker.coverage(text, w.covered, w.replacementBytes, final)
		w.covered, w.replacementBytes = covered, replacements
		w.masker.mu.RLock()
		for _, form := range w.masker.forms {
			longest = max(longest, len(form.from))
		}
		w.masker.mu.RUnlock()
	}

	w.covered = append(w.covered, make([]byte, len(text)-len(w.covered))...)
	w.replacementBytes = append(w.replacementBytes, make([]byte, len(text)-len(w.replacementBytes))...)
	for _, span := range spans {
		for i := span.Start; i < span.End; i++ {
			w.covered[i] = 1
			if utf8.RuneStart(text[i]) {
				w.replacementBytes[i] = '*'
			}
		}
	}
	end := max(0, len(text)-longest)
	lineEnd := strings.LastIndexByte(text, '\n') + 1
	end = max(end, lineEnd)
	// A normalized match can span arbitrarily many removed bytes. Retain an
	// unfinished line containing those bytes rather than release a secret prefix.
	if strings.ContainsAny(text[lineEnd:], " \t\r\f\v\x1b") {
		end = lineEnd
	}
	end = min(end, w.masker.ClaudeCredential().CredentialTail(text))
	if final {
		end = len(text)
	}
	for end > 0 && end < len(text) && !utf8.RuneStart(text[end]) {
		end--
	}
	if err := writeAll(w.out, coveredText(text[:end], w.covered[:end], w.replacementBytes[:end])); err != nil {
		return err
	}
	w.livePending = append([]byte(nil), w.livePending[end:]...)
	w.covered = append([]byte(nil), w.covered[end:]...)
	w.replacementBytes = append([]byte(nil), w.replacementBytes[end:]...)
	return nil
}

// SetClaudeCredential installs the independent Claude masker without exposing it
// through Live, which is shared with the gateway and relay.
func (m *Masker) SetClaudeCredential(claude *livemask.Masker) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.claude = claude
}

func (m *Masker) ClaudeCredential() *livemask.Masker {
	if m == nil {
		return nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.claude
}

func (m *Masker) writerMasker() (*livemask.Masker, bool) {
	live := m.Live()
	return live, live != nil || m.ClaudeCredential() != nil
}
