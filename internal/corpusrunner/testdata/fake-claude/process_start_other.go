//go:build !darwin && !linux

package main

import "errors"

func processStart(int) (string, error) { return "", errors.New("process start is not supported here") }
