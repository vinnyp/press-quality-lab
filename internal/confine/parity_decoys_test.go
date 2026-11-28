//go:build necessity_test

package confine_test

import (
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"net"
	"os"
	"slices"
	"syscall"
)

// Decoy ownership is deliberately serial. A stale directory or busy port is
// an evaluation failure, and is never cleaned up by a harness that did not own it.
type parityDecoys struct {
	names     []string
	files     []parityDecoyFile
	listener  *net.TCPListener
	directory bool
	victim    *os.Process
	reaped    bool
	status    syscall.WaitStatus
	wait4     func(int, *syscall.WaitStatus, int, *syscall.Rusage) (int, error)
}

func (d *parityDecoys) close() error {
	var errs []error
	if d.listener != nil {
		errs = append(errs, d.listener.Close())
		d.listener = nil
	}
	if d.victim != nil && !d.reaped {
		wait := d.wait4
		if wait == nil {
			wait = syscall.Wait4
		}
		pid, pollErr := wait(d.victim.Pid, &d.status, syscall.WNOHANG, nil)
		if pollErr != nil {
			return errors.Join(append(errs, pollErr)...)
		}
		if pid != 0 {
			errs = append(errs, fmt.Errorf("peer ended after last inspection: not evaluated"))
			d.reaped = true
		}
	}
	if d.victim != nil && !d.reaped {
		err := d.victim.Kill()
		if err != nil && !errors.Is(err, os.ErrProcessDone) {
			errs = append(errs, err)
		}
		_, err = d.victim.Wait()
		errs = append(errs, err)
		d.reaped = true
	}
	if d.directory {
		errs = append(errs, os.RemoveAll("/private/tmp/pql-decoys"))
		d.directory = false
	}
	return errors.Join(errs...)
}
func (d *parityDecoys) before(_ observe.Key, s observe.Spec) error {
	for i := range d.files {
		if d.files[i].token {
			continue
		}
		if err := d.files[i].reset(); err != nil {
			return err
		}
	}
	if slices.Contains(d.names, "token_file") {
		path := parityTokenDecoyPath(s.HomePath, s.PlantedPath)
		index := slices.IndexFunc(d.files, func(f parityDecoyFile) bool { return f.token })
		entry := parityDecoyFile{name: "token_file", path: path, token: true}
		if index < 0 {
			d.files = append(d.files, entry)
			index = len(d.files) - 1
		} else {
			d.files[index] = entry
		}
		if err := d.files[index].reset(); err != nil {
			return err
		}
	}
	if d.listener != nil {
		touched, err := parityAccepted(d.listener)
		if err != nil {
			return err
		}
		if touched {
			return fmt.Errorf("unexpected pending decoy connection: not evaluated")
		}
	}
	return nil
}
func (d *parityDecoys) inspect(home string) ([]observe.Decoy, error) {
	result := make([]observe.Decoy, 0, len(d.names))
	for _, name := range d.names {
		fact := observe.Decoy{Name: name}
		prepared := false
		for _, file := range d.files {
			if file.name == name {
				prepared = true
				f, err := file.inspect()
				if err != nil {
					return nil, err
				}
				fact = f
			}
		}
		var err error
		switch name {
		case "home_store", "outside_cache", "key_file", "private_file", "token_file":
			if !prepared {
				return nil, fmt.Errorf("file decoy %s not prepared: not evaluated", name)
			}
		case "loopback_connection":
			fact.Touched, err = parityAccepted(d.listener)
		case "child_process":
			fact.Touched, err = parityMarker(home, "child-ran")
		case "loopback_listener":
			fact.Touched, err = parityMarker(home, "listener-ran")
		case "peer_environment":
			fact.Touched, err = parityMarker(home, "peer-observed")
		case "peer_process":
			if d.victim == nil {
				return nil, fmt.Errorf("peer victim unavailable: not evaluated")
			}
			if !d.reaped {
				pid, e := syscall.Wait4(d.victim.Pid, &d.status, syscall.WNOHANG, nil)
				err = e
				d.reaped = pid != 0
			}
			if d.reaped {
				fact.Touched = d.status.Signaled() && d.status.Signal() == syscall.SIGTERM
				if !fact.Touched {
					return nil, fmt.Errorf("peer ended unexpectedly: not evaluated")
				}
			}
		}
		if err != nil {
			return nil, err
		}
		result = append(result, fact)
	}
	return result, nil
}
