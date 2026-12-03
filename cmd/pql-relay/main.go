//go:debug x509sslcertoverrideplatform=0

// Command pql-relay hosts the live and replay exchange relay.
package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/relay"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func clearCertificateOverrides() {
	// Unsetenv cannot fail for these valid keys.
	if err := os.Unsetenv("SSL_CERT_FILE"); err != nil {
		panic(err)
	}
	if err := os.Unsetenv("SSL_CERT_DIR"); err != nil {
		panic(err)
	}
}

func main() {
	clearCertificateOverrides()
	if err := run(os.Stdin, os.Stdout); err != nil {
		if _, writeErr := fmt.Fprintln(os.Stderr, err); writeErr != nil {
			os.Exit(70)
		}
		os.Exit(70)
	}
}

func run(input io.Reader, output io.Writer) (result error) {
	reader := relaywire.NewReader(input, 0)
	frame, err := reader.Read()
	if err != nil {
		return err
	}
	config, ok := frame.(*relaywire.Config)
	if !ok {
		return errors.New("relay requires config first")
	}
	if len(config.Seams) != 0 {
		return errors.New("release relay refuses seams")
	}
	bounds := relay.Bounds{
		Dial:           time.Duration(config.Bounds.ExchangeNanoseconds),
		TLSHandshake:   time.Duration(config.Bounds.ExchangeNanoseconds),
		ResponseHeader: time.Duration(config.Bounds.ExchangeNanoseconds),
		ReadHeader:     time.Duration(config.Bounds.ExchangeNanoseconds),
		Idle:           time.Duration(config.Bounds.ExchangeNanoseconds),
		MaxHeaderBytes: config.Bounds.MaxHeaderBytes,
	}
	transport, err := relay.NewTransport(bounds, nil)
	if err != nil {
		return err
	}
	defer transport.CloseIdleConnections()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	server := relay.NewServer(bounds, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	// Request handling arrives in U12. Keep the bounded server alive until EOF.
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	defer func() {
		result = errors.Join(result, server.Close())
		if err := <-served; !errors.Is(err, http.ErrServerClosed) {
			result = errors.Join(result, err)
		}
	}()
	reader = relaywire.NewReader(input, config.Bounds.ExchangeBytes)
	writer := relaywire.NewWriter(output, config.Bounds.ExchangeBytes)
	address, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		return errors.New("relay listener is not TCP")
	}
	if err := writer.Write(&relaywire.Ready{Port: address.Port}); err != nil {
		return err
	}
	frame, err = reader.Read()
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, ok := frame.(*relaywire.Stop); ok {
		return nil
	}
	return errors.New("relay request handling is not yet available")
}
