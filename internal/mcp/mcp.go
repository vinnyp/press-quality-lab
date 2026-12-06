// Package mcp provides the stream boundary for MCP server exchanges.
package mcp

import (
	"bufio"
	"encoding/json"
	"io"
)

// Message holds an MCP wire document.
type Message struct{ Document json.RawMessage }

// Reader buffers an MCP stream.
func Reader(r io.Reader) *bufio.Reader { return bufio.NewReader(r) }
