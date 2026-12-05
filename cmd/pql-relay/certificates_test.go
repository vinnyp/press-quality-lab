package main

import (
	"debug/buildinfo"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
)

func TestClearCertificateOverrides(t *testing.T) {
	t.Setenv("SSL_CERT_FILE", "synthetic.pem")
	t.Setenv("SSL_CERT_DIR", "synthetic-roots")
	t.Setenv("GODEBUG", "x509sslcertoverrideplatform=1")
	clearCertificateOverrides()
	for _, key := range []string{"SSL_CERT_FILE", "SSL_CERT_DIR"} {
		if _, ok := os.LookupEnv(key); ok {
			t.Errorf("%s remains set", key)
		}
	}
}

func TestMainClearsCertificatesFirst(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "main" {
			continue
		}
		if len(fn.Body.List) == 0 {
			t.Fatal("empty main")
		}
		statement, ok := fn.Body.List[0].(*ast.ExprStmt)
		if !ok {
			t.Fatal("first statement is not a call")
		}
		call, ok := statement.X.(*ast.CallExpr)
		if !ok {
			t.Fatal("first statement is not a call")
		}
		name, ok := call.Fun.(*ast.Ident)
		if !ok || name.Name != "clearCertificateOverrides" {
			t.Fatal("certificate overrides not cleared first")
		}
		return
	}
	t.Fatal("main missing")
}

func TestReleaseCertificateDefault(t *testing.T) {
	t.Setenv("GOOS", "linux")
	t.Setenv("GOARCH", "amd64")
	t.Setenv("CGO_ENABLED", "0")
	path := filepath.Join(t.TempDir(), "pql-relay")
	suitebuild.Build(t, "cmd/pql-relay", "", path)
	info, err := buildinfo.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, setting := range info.Settings {
		if setting.Key == "DefaultGODEBUG" {
			for _, value := range strings.Split(setting.Value, ",") {
				if value == "x509sslcertoverrideplatform=0" {
					return
				}
			}
			t.Fatalf("certificate default missing: %s", setting.Value)
		}
	}
	t.Fatal("DefaultGODEBUG absent")
}
