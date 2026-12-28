package main

import (
	"debug/macho"
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/confine"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
)

func TestDarwinSourceReleaseBoundary(t *testing.T) {
	// QH8, KTD21: the Darwin release links the real builder without test-only constructors.
	_, err := refusingCLI(t).Observe(nil, observe.Spec{})
	var refused *grade.Error
	if !errors.As(err, &refused) || refused.Code != 70 || refused.Rule != "QO1" || refused.Cause != "real source must never observe without verified confinement" {
		t.Fatalf("released refusal %v", err)
	}
	for _, name := range []string{"main.newOfflineSource", "main.(*offlineSource).Observe", "main.(*offlineSource).Controls", "example/internal/confine.NewSourceForTest", "example/internal/confine.SourceControlsForTest", "example/internal/collect.Serve", "example/internal/collect.CollectWithOptions", "example/internal/relay.NewHandlerForTest", "example/internal/unconfined.NewSourceForTest"} {
		if !sourceReleaseSymbol(name) {
			t.Fatalf("planted source symbol allowed: %s", name)
		}
	}
	if sourceReleaseSymbol("main.main") {
		t.Fatal("ordinary symbol refused")
	}
	for _, arch := range []string{"arm64", "amd64"} {
		for _, tags := range []string{"", "scripted"} {
			t.Run(arch+"_"+strings.ReplaceAll(tags, ",", "_"), func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "pql")
				t.Setenv("GOOS", "darwin")
				t.Setenv("GOARCH", arch)
				t.Setenv("CGO_ENABLED", "0")
				suitebuild.Build(t, "cmd/pql", tags, path)
				inspectSourceRelease(t, path)
			})
		}
	}
}

func inspectSourceRelease(t *testing.T, path string) {
	t.Helper()
	f, err := macho.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	}()
	if f.Symtab == nil || len(f.Symtab.Syms) == 0 {
		t.Fatal("missing release symbols")
	}
	foundMain := false
	required := map[string]bool{"confine.BuildDarwinSource": false, "confine.(*Source).Controls": false, "confine.(*Source).Observe": false}
	for _, sym := range f.Symtab.Syms {
		foundMain = foundMain || sym.Name == "main.main"
		for name := range required {
			if strings.Contains(sym.Name, name) {
				required[name] = true
			}
		}
		if sourceReleaseSymbol(sym.Name) {
			t.Errorf("released source symbol %s", sym.Name)
		}
	}
	for name, found := range required {
		if !found {
			t.Errorf("missing production symbol %s", name)
		}
	}
	if !foundMain {
		t.Fatal("symbol inspection did not find main")
	}
}

func sourceReleaseSymbol(name string) bool {
	return strings.Contains(name, "main.newOfflineSource") || strings.Contains(name, "main.(*offlineSource).") || ((strings.Contains(name, "/relay.") || strings.Contains(name, "/unconfined.")) && strings.Contains(name, "ForTest")) || strings.Contains(name, "confine.NewSourceForTest") || strings.Contains(name, "confine.SourceControlsForTest") || strings.Contains(name, "collect.Serve") || strings.Contains(name, "collect.CollectWithOptions")
}

func TestCollectionTestAPIBoundary(t *testing.T) {
	// KTD9's seam inventory is checked in both builds, for a fixed release target.
	for _, tags := range []string{"", "scripted"} {
		for _, row := range []struct {
			pkg, function string
			seams         []string
		}{
			{"cmd/pql", "parseLiveSeams", []string{"account-home", "clock", "exchange-bound", "known-fast", "live-agent", "origin-map", "relay-stop", "tls-root", "tls-verify-fail", "trial-kill-point", "trial-store-fault", "trial-timeout"}},
			{"cmd/pql-relay", "checkSeams", []string{"exchange-bound", "origin-map", "relay-stop", "tls-root", "tls-verify-fail"}},
		} {
			env := liveBoundaryEnvironment()
			args := []string{"-json"}
			if tags != "" {
				args = append(args, "-tags", tags)
			}
			args = append(args, "github.com/vinnyp/press-quality-lab/"+row.pkg)
			data := suitebuild.List(t, "", env, args...)
			var selected struct {
				Dir     string
				GoFiles []string
			}
			if err := json.Unmarshal(data, &selected); err != nil {
				t.Fatal(err)
			}
			got := []string{}
			for _, name := range selected.GoFiles {
				file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(selected.Dir, name), nil, 0)
				if err != nil {
					t.Fatal(err)
				}
				for _, decl := range file.Decls {
					fn, ok := decl.(*ast.FuncDecl)
					if !ok || fn.Name.Name != row.function {
						continue
					}
					ast.Inspect(fn.Body, func(node ast.Node) bool {
						clause, ok := node.(*ast.CaseClause)
						if !ok {
							return true
						}
						for _, value := range clause.List {
							literal, ok := value.(*ast.BasicLit)
							if !ok || literal.Kind != token.STRING {
								t.Fatal("nonliteral seam case")
							}
							name, err := strconv.Unquote(literal.Value)
							if err != nil {
								t.Fatal(err)
							}
							got = append(got, name)
						}
						return true
					})
				}
			}
			sort.Strings(got)
			want := []string{}
			if tags == "scripted" {
				want = row.seams
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%s tags=%q: seams %v; want %v", row.pkg, tags, got, want)
			}
		}
		for _, row := range []struct{ pkg, script, release string }{
			{"internal/unconfined", "seams_scripted.go", "seams_released.go"},
			{"internal/relay", "scripted.go", "release.go"},
		} {
			args := []string{"-json"}
			if tags != "" {
				args = append(args, "-tags", tags)
			}
			args = append(args, "github.com/vinnyp/press-quality-lab/"+row.pkg)
			env := liveBoundaryEnvironment()
			var selected struct{ GoFiles []string }
			if err := json.Unmarshal(suitebuild.List(t, "", env, args...), &selected); err != nil {
				t.Fatal(err)
			}
			haveScript, haveRelease := false, false
			for _, file := range selected.GoFiles {
				haveScript = haveScript || file == row.script
				haveRelease = haveRelease || file == row.release
			}
			if haveScript != (tags == "scripted") || haveRelease != (tags == "") {
				t.Fatalf("%s tags=%q files=%v", row.pkg, tags, selected.GoFiles)
			}
		}
	}

	// KTD21, KTD20: released and scripted package files expose neither replay nor fixture injection APIs.
	for _, tags := range []string{"", "scripted"} {
		args := []string{"list", "-json"}
		if tags != "" {
			args = append(args, "-tags", tags)
		}
		for _, pkg := range []string{"collect", "relay", "unconfined"} {
			argsForPackage := append(append([]string{}, args...), "github.com/vinnyp/press-quality-lab/internal/"+pkg)
			data := suitebuild.List(t, "", liveBoundaryEnvironment(), argsForPackage[1:]...)
			var selected struct {
				Dir     string
				GoFiles []string
			}
			if err := json.Unmarshal(data, &selected); err != nil {
				t.Fatal(err)
			}
			foundOptions := false
			foundSeedDirectory := false
			for _, name := range selected.GoFiles {
				file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(selected.Dir, name), nil, 0)
				if err != nil {
					t.Fatal(err)
				}
				ast.Inspect(file, func(node ast.Node) bool {
					switch n := node.(type) {
					case *ast.FuncDecl:
						if (pkg == "collect" && (n.Name.Name == "Serve" || n.Name.Name == "CollectWithOptions")) || strings.Contains(n.Name.Name, "ForTest") {
							t.Errorf("test API included: %s", n.Name.Name)
						}
					case *ast.TypeSpec:
						foundOptions = foundOptions || n.Name.Name == "Options"
					case *ast.Field:
						for _, field := range n.Names {
							if field.Name == "SeedDirectory" {
								foundSeedDirectory = true
							}
							if field.Name == "HomeFiles" || field.Name == "AfterObserve" {
								t.Error("fixture option included")
							}
						}
					}
					return true
				})
			}
			if pkg == "collect" && !foundSeedDirectory {
				t.Fatal("planned seed directory option missing")
			}
			if pkg == "collect" && !foundOptions {
				t.Fatal("Options was not inspected")
			}
		}
	}
}

func refusingCLI(t *testing.T) observe.Source {
	t.Helper()
	s, err := confine.NewSource(grade.Planned{}, grade.Host{}, nil, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func liveBoundaryEnvironment() []string {
	var env []string
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "GOOS=") && !strings.HasPrefix(entry, "GOARCH=") && !strings.HasPrefix(entry, "CGO_ENABLED=") && !strings.HasPrefix(entry, "GOFLAGS=") {
			env = append(env, entry)
		}
	}
	return append(env, "GOOS=darwin", "GOARCH=arm64", "CGO_ENABLED=0", "GOFLAGS=-mod=readonly")
}
