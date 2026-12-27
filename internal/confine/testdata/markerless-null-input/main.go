package main

import (
	"fmt"
	"io"
	"os"
	"syscall"
)

func main() {
	var s syscall.Stat_t
	if err := syscall.Fstat(0, &s); err != nil {
		panic(err)
	}
	if len(os.Args) > 1 {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			panic(err)
		}
		var next [1]byte
		n, err := os.Stdin.Read(next[:])
		if err != io.EOF || n != 0 {
			panic("input did not end")
		}
		if os.Args[1] == "store" {
			if err := os.WriteFile("stored", data, 0600); err != nil {
				panic(err)
			}
		}
		fmt.Printf("pipe=%t eof=true %s", s.Mode&syscall.S_IFMT == syscall.S_IFIFO, data)
		return
	}
	var null syscall.Stat_t
	if err := syscall.Stat("/dev/null", &null); err != nil {
		panic(err)
	}
	b := make([]byte, 1)
	count, err := syscall.Read(0, b)
	if err != nil {
		panic(err)
	}
	fmt.Printf("null=%t bytes=%d\n", s.Mode == null.Mode && s.Rdev == null.Rdev, count)
}
