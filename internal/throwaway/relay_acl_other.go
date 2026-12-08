//go:build !darwin

package throwaway

import "os"

func relayACL(_ *os.File) error { return nil }
