package throwaway

import (
	"errors"
	"os"
	"syscall"
)

// Pin the child with a no-follow open before creating a Root from its trusted
// descriptor path. Resolving the subject's name a second time would race links.
func openHomeRoot(parent *os.Root, name string) (root *os.Root, err error) {
	return openHomeRootWith(parent, name, nil)
}

func openHomeRootWith(parent *os.Root, name string, pinned func()) (root *os.Root, err error) {
	f, err := openHomeChild(parent, name, syscall.O_RDONLY|syscall.O_DIRECTORY)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	if pinned != nil {
		pinned()
	}
	return os.OpenRoot(homeDescriptorPath(f.Fd()))
}
