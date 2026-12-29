package formtest

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
)

type auditEntry struct {
	SHA256   string   `json:"sha256"`
	Imports  []string `json:"imports,omitempty"`
	Literals []string `json:"literals,omitempty"`
}

var absoluteLiteral = regexp.MustCompile(`(^|[\s"'=:(])/(?:[A-Za-z0-9_.]|$)`)
var addressLiteral = regexp.MustCompile(`(?:[A-Za-z0-9_.-]+|\[[0-9a-fA-F:]+\]):[0-9]+`)
var ipLiteral = regexp.MustCompile(`(?:[0-9]{1,3}\.){3}[0-9]{1,3}|\[[0-9a-fA-F:]+\]`)
var urlLiteral = regexp.MustCompile(`(?:https?|tcp|udp)://[^\s"'<>]+`)

func loopbackHost(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

func forbiddenOSName(name string) bool {
	return name == "TempDir" || name == "UserHomeDir" || name == "StartProcess" || name == "FindProcess" || name == "UserConfigDir" || name == "UserCacheDir"
}

func sensitiveImport(name string) bool {
	return name == "net" || strings.HasPrefix(name, "net/") || name == "os/exec" || name == "os/user" || name == "os/signal" || name == "syscall" || name == "unsafe" || strings.HasPrefix(name, "golang.org/x/") || name == "plugin" || name == "C"
}

// CheckOfflineAudit checks every source, including sources excluded by build tags.
// Only the digests catch a value built at run time.
func CheckOfflineAudit(dir string) error {
	fail := func(name, reason string) error {
		return fmt.Errorf("%s: %s; file must be audited again in testdata/offline-subject/audited.json", name, reason)
	}
	b, err := os.ReadFile(filepath.Join(dir, "audited.json"))
	if err != nil {
		return err
	}
	var entries map[string]auditEntry
	if err := json.Unmarshal(b, &entries); err != nil {
		return err
	}
	seen := map[string]bool{}
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		name, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		name = filepath.ToSlash(name)
		if name == "audited.json" {
			return nil
		}
		entry, ok := entries[name]
		if !ok {
			return fail(name, "not listed")
		}
		seen[name] = true
		if d.Type()&os.ModeSymlink != 0 {
			return fail(name, "symlink")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if hash(data) != entry.SHA256 {
			return fail(name, "digest differs")
		}
		if !strings.HasSuffix(name, ".go") {
			if strings.HasPrefix(name, "plans/") || strings.HasPrefix(name, "computations/") || name == "not-executable.txt" {
				return nil
			}
			return fail(name, "file kind forbidden")
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, data, parser.ParseComments)
		if err != nil {
			return fail(name, err.Error())
		}
		aliases := map[string]bool{}
		for _, imp := range f.Imports {
			value, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			if value == "C" {
				return fail(name, "cgo forbidden")
			}
			if sensitiveImport(value) && !slices.Contains(entry.Imports, value) {
				return fail(name, "unlisted sensitive import "+value)
			}
			if value == "os" {
				alias := "os"
				if imp.Name != nil {
					alias = imp.Name.Name
				}
				aliases[alias] = true
			}
		}
		for _, group := range f.Comments {
			for _, c := range group.List {
				if strings.HasPrefix(c.Text, "//go:linkname") {
					return fail(name, "go:linkname forbidden")
				}
			}
		}
		var found error
		ast.Inspect(f, func(n ast.Node) bool {
			if found != nil {
				return false
			}
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok && aliases[id.Name] && forbiddenOSName(sel.Sel.Name) {
					found = fail(name, "forbidden os."+sel.Sel.Name)
				}
			}
			if id, ok := n.(*ast.Ident); ok && aliases["."] && forbiddenOSName(id.Name) {
				found = fail(name, "forbidden os."+id.Name)
			}
			literal, ok := n.(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return true
			}
			value, err := strconv.Unquote(literal.Value)
			if err != nil {
				found = err
				return false
			}
			// Import paths are declarations, not runtime path literals.
			for _, imp := range f.Imports {
				if imp.Path == literal {
					return true
				}
			}
			addresses := addressLiteral.FindAllString(value, -1)
			ips := ipLiteral.FindAllString(value, -1)
			if ip := net.ParseIP(value); ip != nil {
				ips = append(ips, value)
			}
			for _, address := range ips {
				ip := net.ParseIP(strings.Trim(address, "[]"))
				if ip == nil || !ip.IsLoopback() {
					found = fail(name, "non-loopback address "+address)
					return false
				}
			}
			urls := urlLiteral.FindAllString(value, -1)
			for _, address := range urls {
				u, err := url.Parse(address)
				if err != nil || !loopbackHost(u.Hostname()) {
					found = fail(name, "non-loopback address "+address)
					return false
				}
			}
			for _, address := range addresses {
				host, _, err := net.SplitHostPort(address)
				// Synthetic panic diagnostics contain source locations, not endpoints.
				if strings.HasSuffix(host, ".go") && strings.Contains(value, "goroutine") {
					continue
				}
				if err != nil || !loopbackHost(host) {
					found = fail(name, "non-loopback address "+address)
					return false
				}
			}
			if (absoluteLiteral.MatchString(value) || len(addresses) > 0 || len(ips) > 0 || len(urls) > 0) && !slices.Contains(entry.Literals, value) {
				found = fail(name, "unlisted sensitive literal "+strconv.Quote(value))
			}
			return true
		})
		return found
	})
	if err != nil {
		return err
	}
	for name := range entries {
		if !seen[name] {
			return fail(name, "listed but absent")
		}
	}
	return nil
}

// BuildOffline builds an audited form for the current system, without a recording.
func BuildOffline(t testing.TB, form string) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("locate offline forms")
	}
	source := filepath.Join(filepath.Dir(file), "../../testdata/offline-subject")
	if err := CheckOfflineAudit(source); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(source, "plans", form+".json")); err != nil || filepath.Base(form) != form {
		t.Fatalf("unknown offline form %q", form)
	}
	binary := filepath.Join(t.TempDir(), "offline-subject")
	if form == "not-executable" {
		if err := os.WriteFile(binary, read(t, filepath.Join(source, "not-executable.txt")), 0600); err != nil {
			t.Fatal(err)
		}
		return binary
	}
	env := slices.DeleteFunc(os.Environ(), func(value string) bool {
		return strings.HasPrefix(value, "GOOS=") || strings.HasPrefix(value, "GOARCH=")
	})
	env = append(env, "GOOS="+runtime.GOOS, "GOARCH="+runtime.GOARCH)
	suitebuild.BuildAt(t, filepath.Join(filepath.Dir(file), "../.."), "testdata/offline-subject", "form_"+strings.ReplaceAll(form, "-", "_"), binary, env)
	return binary
}
