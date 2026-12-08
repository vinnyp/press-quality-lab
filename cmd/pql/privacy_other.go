//go:build !linux

package main

func protectCredentials() error { return nil }

func credentialPrivacyReport() (string, error) { return "unsupported\n", nil }
