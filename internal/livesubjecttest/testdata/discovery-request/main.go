// discovery-request is a test-only live form whose help attempts an API call.
package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--help" {
		response, err := http.Get(os.Getenv("LIVE_SUBJECT_BASE_URL") + "/widgets")
		if err != nil {
			os.Exit(81)
		}
		if _, err = io.Copy(io.Discard, response.Body); err != nil {
			os.Exit(82)
		}
		if err = response.Body.Close(); err != nil {
			os.Exit(83)
		}
	}
	fmt.Print("observed")
}
