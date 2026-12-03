//go:build netform_store_no_source

package main

import (
	"io"
)

func init() {
	hooks.run = func(args []string, in io.Reader, out io.Writer) error {
		if len(args) == 2 && args[0] == "list" && args[1] == "--local" {
			return renderRun(func(v map[string]any) error { delete(v, "source"); return nil })(args, in, out)
		}
		return runDefault(args, in, out)
	}
}
