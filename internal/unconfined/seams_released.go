//go:build !scripted

package unconfined

import "fmt"

func accountEnvironment(env []string, home string) ([]string, error) {
	if home != "" {
		return nil, fmt.Errorf("account-home seam requires scripted build")
	}
	return env, nil
}
func accountDirectory(home string) (string, error) {
	if home != "" {
		return "", fmt.Errorf("account-home seam requires scripted build")
	}
	return userHome()
}
func knownFastOverride(over bool) error {
	if over {
		return fmt.Errorf("known-fast seam requires scripted build")
	}
	return nil
}
