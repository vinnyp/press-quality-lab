//go:build offline_form_test

package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestResolveHomeAttributes(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, "data.json")
	if err := os.WriteFile(path, []byte("{}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	original := homeGetattr
	defer func() { homeGetattr = original }()
	var paths []string
	homeGetattr = func(path string, attrs homeAttrlist, flags uintptr) ([]byte, error) {
		if attrs != (homeAttrlist{Bitmapcount: 5, Commonattr: 0x2b}) || flags != 1 {
			t.Fatalf("attributes=%+v flags=%d", attrs, flags)
		}
		paths = append(paths, path)
		return original(path, attrs, flags)
	}
	got, err := resolveHomePath(path)
	if err != nil || got != path {
		t.Fatalf("resolve=%q %v", got, err)
	}
	want := []string{}
	prefix := "/"
	for _, part := range strings.Split(strings.TrimPrefix(path, "/"), "/") {
		prefix = filepath.Join(prefix, part)
		want = append(want, prefix)
	}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("getattrlist paths=%v want=%v", paths, want)
	}
}

func TestResolveHomeAttributesOtherDevice(t *testing.T) {
	// QH15: resolving a vnode on another device needs no mount query.
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(home, "pql")
	original := homeGetattr
	defer func() { homeGetattr = original }()
	homeGetattr = func(path string, attrs homeAttrlist, flags uintptr) ([]byte, error) {
		if path != target {
			return original(path, attrs, flags)
		}
		if attrs != (homeAttrlist{Bitmapcount: 5, Commonattr: 0x2b}) || flags != 1 {
			t.Fatalf("path=%q attributes=%+v flags=%d", path, attrs, flags)
		}
		// Length, name reference, device, vnode type, object id, and name.
		return []byte{32, 0, 0, 0, 24, 0, 0, 0, 4, 0, 0, 0,
			255, 255, 255, 255, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
			'p', 'q', 'l', 0}, nil
	}
	got, err := resolveHomePath(target)
	if err != nil || got != target {
		t.Fatalf("resolve=%q %v", got, err)
	}
}
