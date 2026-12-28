//go:build !darwin && (form_resolves_home || offline_form_test)

package main

import "path/filepath"

func resolveHomePath(path string) (string, error) { return filepath.EvalSymlinks(path) }
