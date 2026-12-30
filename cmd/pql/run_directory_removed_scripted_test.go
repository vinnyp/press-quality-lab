//go:build scripted

package main_test

import (
	"path/filepath"
	"strings"
	"testing"

	pql "github.com/vinnyp/press-quality-lab/cmd/pql"
	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
)

func TestRemovedRunDirectoryLiveGrades(t *testing.T) {
	dir := t.TempDir()
	engine := filepath.Join(dir, "pql")
	suitebuild.Build(t, "cmd/pql", "scripted", engine)
	suitebuild.Build(t, "cmd/pql-relay", "scripted", filepath.Join(dir, "pql-relay"))
	cfg, err := fakeapi.Load("../../testdata/fake-api/default.json")
	if err != nil {
		t.Fatal(err)
	}
	api := fakeapi.Start(t, cfg, false)
	pql.RunRemovedDirectoryLiveGrades(t, engine, strings.TrimPrefix(api.URL, "http://"))
}
