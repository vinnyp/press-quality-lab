//go:build netform_closed_port_failure

package main

import (
	"fmt"
	"io"
)

func init() {
	hooks.run = func(args []string, in io.Reader, out io.Writer) error {
		err := runDefault(args, in, out)
		if err != nil && err.Error() == "API unavailable" {
			if _, writeErr := fmt.Fprintln(out, `{"source":"remote"}`); writeErr != nil {
				return writeErr
			}
		}
		return err
	}
}
