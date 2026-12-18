package main

import (
	"bufio"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func main() {
	mode := os.Args[1]
	switch mode {
	case "result", "result_child":
		scanner := bufio.NewScanner(os.Stdin)
		if !scanner.Scan() {
			os.Exit(5)
		}
		if mode == "result_child" {
			child, err := os.StartProcess(os.Args[0], []string{os.Args[0], "hold"}, &os.ProcAttr{Env: []string{}, Files: []*os.File{os.Stdin, os.Stdout, os.Stderr}, Sys: &syscall.SysProcAttr{Setsid: true}})
			if err != nil {
				os.Exit(2)
			}
			if err := child.Release(); err != nil {
				os.Exit(3)
			}
		}
		fmt.Println(`{"type":"result","subtype":"success","is_error":false,"total_cost_usd":0.125}`)

	case "contract":
		_, foreign := os.LookupEnv("PQL_PROCESS_FOREIGN")
		here, err := os.Stat(".")
		var expected os.FileInfo
		if len(os.Args) == 4 {
			expected, _ = os.Stat(os.Args[3])
		}
		if len(os.Args) != 4 || os.Args[2] != "exact" || foreign || os.Getenv("PQL_PROCESS_EXACT") != "given" || err != nil || expected == nil || !os.SameFile(here, expected) || syscall.Getpgrp() != os.Getpid() {
			os.Exit(9)
		}
	case "term":
		signals := make(chan os.Signal, 1)
		signal.Notify(signals, syscall.SIGTERM)
		fmt.Print("ready\n")
		<-signals
		fmt.Print("synthetic-credential\n")
		fmt.Fprint(os.Stderr, "synthetic-credential\n")
	case "exit":
		n, _ := strconv.Atoi(os.Args[2])
		fmt.Print("first\r\nsecond\nlast")
		os.Exit(n)
	case "interactive", "ignore":
		if mode == "ignore" {
			signal.Ignore(syscall.SIGTERM)
		}
		fmt.Print("ready\n")
		s := bufio.NewScanner(os.Stdin)
		for s.Scan() {
			switch s.Text() {
			case "split":
				fmt.Print("par")
				fmt.Fprint(os.Stderr, "synthetic-credential\n")
				time.Sleep(150 * time.Millisecond)
				fmt.Print("tial\n")
			case "out":
				fmt.Print("synthetic-")
				time.Sleep(50 * time.Millisecond)
				fmt.Print("credential")
			case "err":
				fmt.Fprint(os.Stderr, "synthetic-")
				time.Sleep(50 * time.Millisecond)
				fmt.Fprint(os.Stderr, "credential")
			case "line":
				fmt.Print("line\n")
			case "overflow":
				fmt.Fprint(os.Stderr, strings.Repeat("x", 64)+"\nsynthetic-credential\n")
			case "quit":
				return
			}
		}
		if mode == "ignore" {
			for {
				time.Sleep(time.Second)
			}
		}
	case "bounded":
		for _, w := range []*os.File{os.Stdout, os.Stderr} {
			for range 128 {
				fmt.Fprint(w, strings.Repeat("x", 32768))
			}
			fmt.Fprint(w, "synthetic-")
			// Wait for the parent to observe the prefix before finishing it.
			var ack [1]byte
			if _, err := os.Stdin.Read(ack[:]); err != nil {
				os.Exit(4)
			}
			fmt.Fprint(w, "credential")
			if w == os.Stdout {
				fmt.Fprint(w, "\nnext\n"+strings.Repeat("z", 100))
			}
		}
	case "hang":
		for {
			time.Sleep(time.Second)
		}
	case "flood_out", "flood_err":
		w := os.Stdout
		if mode == "flood_err" {
			w = os.Stderr
		}
		for {
			if _, err := fmt.Fprintln(w, strings.Repeat("x", 4096)); err != nil {
				return
			}
		}
	case "child":
		p, err := os.StartProcess(os.Args[0], []string{os.Args[0], "hold"}, &os.ProcAttr{Env: []string{}, Files: []*os.File{os.Stdin, os.Stdout, os.Stderr}, Sys: &syscall.SysProcAttr{Setsid: true}})
		if err != nil {
			os.Exit(2)
		}
		fmt.Printf("%d\n", p.Pid)
		if err := p.Release(); err != nil {
			os.Exit(3)
		}
	case "hold":
		time.Sleep(2 * time.Second)
	}
}
