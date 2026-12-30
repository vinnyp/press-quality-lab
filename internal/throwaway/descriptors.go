package throwaway

import (
	"errors"
	"os"
	"runtime"
)

// ProcessDescriptorNames lists descriptor numbers without inspecting their
// targets. A target may be a used home whose ACL denies metadata reads.
func ProcessDescriptorNames() ([]string, error) {
	path := "/dev/fd"
	if runtime.GOOS == "linux" {
		path = "/proc/self/fd"
	}
	directory, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	names, readErr := directory.Readdirnames(-1)
	return names, errors.Join(readErr, directory.Close())
}
