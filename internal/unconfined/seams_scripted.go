//go:build scripted

package unconfined

import (
	"fmt"
	"path/filepath"
	"strings"
)

func accountEnvironment(env []string, home string) ([]string, error) {
	for _, e := range env {
		if strings.HasPrefix(e, "LIVE_SUBJECT_ACCOUNT_HOME=") {
			return nil, fmt.Errorf("reserved account-home environment name")
		}
	}
	if home == "" {
		return env, nil
	}
	if !filepath.IsAbs(home) || strings.ContainsRune(home, 0) {
		return nil, fmt.Errorf("invalid account-home seam")
	}
	return append(env, "LIVE_SUBJECT_ACCOUNT_HOME="+home), nil
}
func accountDirectory(home string) (string, error) {
	if home != "" {
		if !filepath.IsAbs(home) {
			return "", fmt.Errorf("invalid account-home seam")
		}
		return home, nil
	}
	return userHome()
}
func knownFastOverride(bool) error { return nil }
