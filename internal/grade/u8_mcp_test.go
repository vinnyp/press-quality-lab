package grade

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestU8MCPFile(t *testing.T) {
	o, _, _ := fixture(t)
	s := inputSubject(t)
	// The input reader is shared with binary validation and operates before any
	// subject process. The parser independently owns the MCP declaration shape.
	mcp := strictjson.Object{"executable": "bin/server"}
	s["live"] = strictjson.Object{"mcp": mcp}
	name := filepath.Join(filepath.Dir(o.SubjectFile), "bin/server")
	writeInput(t, name, "synthetic MCP")
	resolved, e := filepath.EvalSymlinks(name)
	if e != nil {
		t.Fatal(e)
	}
	first, err := planningInput(o, s)
	if err != nil {
		t.Fatal(err)
	}
	if first.MCPExecutable == nil || first.MCPExecutable.Path != resolved || first.MCPExecutable.Digest == "" {
		t.Fatalf("missing MCP observation: %+v", first.MCPExecutable)
	}
	writeInput(t, name, "changed synthetic MCP")
	second, err := planningInput(o, s)
	if err != nil {
		t.Fatal(err)
	}
	if second.MCPExecutable == nil || first.MCPExecutable.Digest == second.MCPExecutable.Digest {
		t.Fatal("changed MCP not digested")
	}
	for _, name := range []string{"../outside", "bin", "bin/missing"} {
		mcp["executable"] = name
		_, err := planningInput(o, s)
		if err == nil {
			t.Fatalf("accepted %s", name)
		}
		var e *Error
		if !errors.As(err, &e) || e.Rule != "QS8" || e.Code != 2 {
			t.Fatalf("wrong refusal: %v", err)
		}
	}
	mcp["executable"] = "bin/server"
	if err := os.Symlink("missing", filepath.Join(filepath.Dir(o.SubjectFile), "bin/link")); err != nil {
		t.Fatal(err)
	}
	mcp["executable"] = "bin/link"
	_, err = planningInput(o, s)
	var refusal *Error
	if !errors.As(err, &refusal) || refusal.Rule != "QS8" {
		t.Fatalf("unresolved link: %v", err)
	}
}
