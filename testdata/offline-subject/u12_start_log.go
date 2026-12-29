//go:build form_u12_start_log

package main

import "os"

// The released-command test uses this witness to count actual subject starts.
func init() {
	path := os.Getenv("PQL_SYNTHETIC_START_LOG")
	if path == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		panic(err)
	}
	_, writeErr := f.WriteString("started\n")
	closeErr := f.Close()
	if writeErr != nil {
		panic(writeErr)
	}
	if closeErr != nil {
		panic(closeErr)
	}
}
