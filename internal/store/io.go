package store

import (
	"errors"
	"os"
)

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

// durableWrite publishes whole bytes using the record store's durability order.
// A failed write may leave a private temporary file for diagnosis.
func durableWrite(io *fileIO, dir, prefix, path string, data []byte) (string, error) {
	f, err := io.temporary(dir, prefix)
	if err != nil {
		return "", err
	}
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		return "", err
	}
	if err = io.move(f.Name(), path); err != nil {
		return "", err
	}
	return path, io.sync(dir)
}
