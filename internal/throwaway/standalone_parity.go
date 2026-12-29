//go:build necessity_test

package throwaway

// ParityHomeDigestsStandalone operates on an owner-created home without workspace provenance.
func ParityHomeDigestsStandalone(home, canary string) (map[string]string, map[string]int, error) {
	return ParityHomeDigests(home, canary, standaloneWorkspace)
}

// ParityHomeDigestsCheckedStandalone operates on an owner-created home without workspace provenance.
func ParityHomeDigestsCheckedStandalone(home, canary string, expected map[string]string) (digests map[string]string, counts map[string]int, err error) {
	return ParityHomeDigestsChecked(home, canary, expected, standaloneWorkspace)
}
