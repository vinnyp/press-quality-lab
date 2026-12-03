//go:build netform_echo_bad_key

package main

import (
	"fmt"
	"io"
	"os"
)

func init() {
	hooks.run = func(args []string, in io.Reader, out io.Writer) error {
		err := runDefault(args, in, out)
		if err != nil && err.Error() == "API status 401" {
			return fmt.Errorf("%s: %s", err, os.Getenv("LIVE_SUBJECT_API_KEY"))
		}
		return err
	}
}
