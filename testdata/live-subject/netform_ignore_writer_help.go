//go:build netform_ignore_writer_help

package main

import (
	"io"
)

func init() {
	hooks.run = func(args []string, in io.Reader, out io.Writer) error {
		if len(args) == 2 && args[0] == "create" && args[1] == "--help" {
			args = args[:1]
		}
		return runDefault(args, in, out)
	}
}
