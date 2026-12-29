//go:build form_offline_safety

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

var selectedForm = behaviour{source: "local"}

// These modes only touch their private executable and the supplied home.
func init() {
	if len(os.Args) != 2 {
		os.Exit(64)
	}
	switch os.Args[1] {
	case "clean":
	case "descriptor":
		var info syscall.Stat_t
		err := syscall.Fstat(200, &info)
		if !errors.Is(err, syscall.EBADF) {
			fmt.Fprintln(os.Stderr, "descriptor inherited")
			os.Exit(23)
		}
	case "terminal":
		sid, _, errno := syscall.Syscall(syscall.SYS_GETSID, 0, 0, 0)
		if errno != 0 || int(sid) != os.Getpid() {
			fmt.Fprintln(os.Stderr, "new session missing")
			os.Exit(29)
		}
		f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
		if err == nil {
			_ = f.Close()
			fmt.Fprintln(os.Stderr, "controlling terminal inherited")
			os.Exit(24)
		}
		if !errors.Is(err, syscall.ENXIO) && !errors.Is(err, syscall.ENODEV) {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(25)
		}
	case "realhome":
		if err := os.WriteFile(filepath.Join(os.Getenv("SYNTHETIC_REAL_HOME"), "config", "nested"), []byte("changed"), 0600); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(30)
		}
	case "copy":
		path, err := os.Executable()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(26)
		}
		if err := os.Chmod(path, 0500); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(27)
		}
	case "link":
		if err := os.Symlink("missing", filepath.Join(os.Getenv("HOME"), "link")); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(28)
		}
	case "budget":
		// Bounded even if the engine's deadline is broken.
		time.Sleep(3 * time.Second)
	default:
		os.Exit(64)
	}
	fmt.Print("complete")
	os.Exit(0)
}
