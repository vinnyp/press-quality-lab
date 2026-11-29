package store

import "os"

// fileIO keeps filesystem faults local to a store instance.
type privateFile interface {
	Name() string
	Chmod(os.FileMode) error
	Write([]byte) (int, error)
	Sync() error
	Close() error
}
type fileIO struct {
	rename        func(string, string) error
	createTemp    func(string, string) (privateFile, error)
	link          func(string, string) error
	remove        func(string) error
	syncDirectory func(string) error
}

func (f *fileIO) temporary(dir, prefix string) (privateFile, error) {
	if f != nil && f.createTemp != nil {
		return f.createTemp(dir, prefix)
	}
	return os.CreateTemp(dir, prefix)
}
func (f *fileIO) publish(from, to string) error {
	if f != nil && f.link != nil {
		return f.link(from, to)
	}
	return os.Link(from, to)
}
func (f *fileIO) sync(path string) error {
	if f != nil && f.syncDirectory != nil {
		return f.syncDirectory(path)
	}
	return syncDirectory(path)
}

func (f *fileIO) move(from, to string) error {
	if f != nil && f.rename != nil {
		return f.rename(from, to)
	}
	return os.Rename(from, to)
}
