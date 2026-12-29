package throwaway

import (
	"errors"
	"os"
	"syscall"
)

func temporaryHomeHooks(workspace ...*Workspace) homeHooks {
	h := defaultHomeHooks(openHomeFile)
	h.root = func(home string) (*os.Root, error) { return openTemporaryHome(home, workspace...) }
	return h
}

// Seeds belong to the owner and may span volumes. Their entries still use
// no-follow opens, but do not inherit the temporary home's disk restriction.
func seedHomeHooks() homeHooks {
	h := defaultHomeHooks(openSeedFile)
	h.root = os.OpenRoot
	h.openRoot = openSeedRoot
	h.allowOtherDevices = true
	return h
}

func checkInspectionDevice(root *os.Root, name string, h homeHooks) error {
	if h.allowOtherDevices {
		return nil
	}
	return checkHomeDevice(root, name, h.device)
}

func openSeedRoot(parent *os.Root, name string) (root *os.Root, err error) {
	f, err := OpenChild(parent, name, syscall.O_RDONLY|syscall.O_DIRECTORY)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	return os.OpenRoot(homeDescriptorPath(f.Fd()))
}

func openSeedFile(root *os.Root, name string) (homeFile, error) {
	var f *os.File
	err := withParentUsing(root, name, func(parent *os.Root, leaf string) error {
		var err error
		f, err = OpenChild(parent, leaf, os.O_RDONLY)
		return err
	}, openSeedRoot)
	return f, err
}
