//go:build !scripted

package main

import (
	"github.com/vinnyp/press-quality-lab/internal/store"
	"io"
)

func configureTrialSeams(commandOptions, *store.TrialStore, io.Writer) {}
