// A synthetic native executable for the offline version preflight tests.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	if len(os.Args) != 2 || os.Args[1] != "--version" {
		os.Exit(3)
	}
	for _, name := range []string{"CLAUDE_CODE_OAUTH_TOKEN", "PQL_TEST_CLAUDE", "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN"} {
		if _, present := os.LookupEnv(name); present {
			os.Exit(4)
		}
	}
	home := os.Getenv("HOME")
	info, err := os.Stat(home)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 || home != os.Getenv("CLAUDE_CONFIG_DIR") {
		os.Exit(5)
	}
	if data, err := os.ReadFile(filepath.Join(filepath.Dir(os.Args[0]), "mode")); err == nil {
		switch string(data) {
		case "fail":
			fmt.Println("2.1.346")
			os.Exit(1)
		case "empty":
			return
		case "flood":
			fmt.Print("2.1.346\n" + strings.Repeat("x", 4089))
			return
		case "stderr":
			fmt.Println("2.1.346")
			fmt.Fprint(os.Stderr, strings.Repeat("x", 4089))
			return
		case "long":
			fmt.Println(strings.Repeat("x", 257))
			return
		case "hang":
			time.Sleep(time.Minute)
			return
		case "max_line":
			fmt.Println(strings.Repeat("x", 256))
			return
		case "boundary":
			fmt.Print("2.1.346\n" + strings.Repeat("x", 4088))
			return
		}
	}
	fmt.Println(" 2.1.346 ")
	fmt.Println(home)
}
