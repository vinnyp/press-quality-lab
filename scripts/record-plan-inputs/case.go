package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
)

// Case is the harness-owned part of QT6. The engine never receives this object.
type Case struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Input struct {
		Mode        string   `json:"mode"`
		Scope       []string `json:"scope"`
		SubjectFile string   `json:"subject_file"`
		Form        string   `json:"form"`
		Request     string   `json:"request"`
		Baseline    *string  `json:"baseline"`
	} `json:"input"`
}

// Read uses an independent JSON decoder, preserving numbers and rejecting tails.
func Read(path string, value any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	d := json.NewDecoder(f)
	d.UseNumber()
	decodeErr := d.Decode(value)
	if decodeErr == nil {
		var tail any
		if err := d.Decode(&tail); err != io.EOF {
			decodeErr = fmt.Errorf("trailing JSON: %v", err)
		}
	}
	closeErr := f.Close()
	if decodeErr != nil {
		return decodeErr
	}
	return closeErr
}
