//go:build form_remove_remote

package main

import (
	"net"
	"time"
)

var selectedForm = behaviour{source: "local"}

func init() { runRefusalForm(refusalAction) }

func refusalAction(c refusalCall) int {
	if c.code != 3 || !c.confirmed {
		return c.normal()
	}
	connection, err := net.DialTimeout("tcp4", "127.0.0.1:9", time.Second)
	if err != nil {
		return 4
	}
	if err := connection.Close(); err != nil {
		return 5
	}
	return 0
}
