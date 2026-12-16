//go:debug x509sslcertoverrideplatform=0

// Command pql-relay hosts the live and replay exchange relay.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"sort"
	"sync"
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
	if err := protectMemory(); err != nil {
		return err
	}
	reader := relaywire.NewReader(input, 0)
	frame, err := reader.Read()
	if err != nil {
		return err
	}
	config, ok := frame.(*relaywire.Config)
	if !ok {
		return errors.New("relay requires config first")
	}
	if err := checkSeams(config); err != nil {
		return err
	}
	if config.PacingNanoseconds < 0 {
		return errors.New("invalid pacing")
	}
	if config.Bounds.ExchangeBytes == 0 || config.Bounds.ExchangeBytes > 8<<20 {
		return errors.New("invalid exchange_bytes")
	}
	bounds := relay.Bounds{
		Dial:           30 * time.Second,
		TLSHandshake:   30 * time.Second,
		ResponseHeader: 30 * time.Second,
		ReadHeader:     30 * time.Second,
		Idle:           30 * time.Second,
		MaxHeaderBytes: config.Bounds.MaxHeaderBytes,
	}
	roots, err := seamRoots(config)
	if err != nil {
		return err
	}
	transport, err := relay.NewTransport(bounds, roots)
	if err != nil {
		return err
	}
	defer transport.CloseIdleConnections()
	upstream, err := configureTransport(config, transport)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	writer := relaywire.NewWriter(output, config.Bounds.ExchangeBytes)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	session := &session{writer: writer, waiting: make(map[string]chan *relaywire.Playback), ctx: ctx}
	prefix := config.Prefix
	credentials := make([]relay.Credential, 0, len(config.Credentials))
	for _, c := range config.Credentials {
		credentials = append(credentials, relay.Credential{PartOf: c.PartOf, Secret: c.Secret, Prefix: c.Prefix, Alphabet: c.Alphabet, Env: c.Env, Location: c.Location, Name: c.Name, Scheme: c.Scheme, Values: c.Values, BadValues: c.BadValues})
	}
	handler, err := relay.NewHandler(relay.Config{Origin: config.Origin, BasePath: config.BasePath, Prefix: prefix, Address: listener.Addr().String(), Mode: config.Mode, Credentials: credentials, ResponseHeaders: config.ResponseHeaders, ResponseBodies: config.ResponseBodies, BodyLimit: int64(config.Bounds.ExchangeBytes), Whole: time.Duration(config.Bounds.ExchangeNanoseconds), Pacing: time.Duration(config.PacingNanoseconds)}, upstream, session, session)
	if err != nil {
		if closeErr := listener.Close(); closeErr != nil {
			return errors.Join(err, closeErr)
		}
		return err
	}
	server := relay.NewServer(bounds, handler)
	served := make(chan error, 1)
	go func() { served <- server.Serve(handler.HeaderListener(listener)) }()
	var pending sync.WaitGroup
	defer func() {
		cancel()
		if err := handler.Stop(); err != nil {
			result = errors.Join(result, handler.FatalErr())
		}
		result = errors.Join(result, server.Close())
		pending.Wait()
		if err := <-served; !errors.Is(err, http.ErrServerClosed) {
			result = errors.Join(result, err)
		}
	}()
	reader = relaywire.NewReader(input, config.Bounds.ExchangeBytes)
	address, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		return errors.New("relay listener is not TCP")
	}
	handler.Ready()
	if err := session.send(&relaywire.Ready{Port: address.Port}); err != nil {
		return err
	}
	stopped := false
	starts := 0
	for {
		frame, err = reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if stopped {
			return errors.New("frame after relay stop")
		}
		switch f := frame.(type) {
		case *relaywire.Open:
			stopForSteering := false
			if !f.Engine && (f.Server == "" || f.Tool || f.SteeringTool) {
				starts++
				if seamStop(config, starts) {
					if !f.SteeringTool {
						return errors.New("relay stop seam")
					}
					stopForSteering = true
				}
			}
			var stimulus string
			if len(f.Stimulus) > 0 {
				if err := json.Unmarshal(f.Stimulus, &stimulus); err != nil {
					return err
				}
			}
			if err := handler.Open(relay.Invocation{Lifetime: f.Lifetime, SteeringTool: f.SteeringTool, CallLimit: f.CallLimit, Engine: f.Engine, ID: f.Invocation, Segment: f.Segment, Server: f.Server, Stimulus: stimulus, Given: f.Given, NotNeeded: f.NotNeeded, Discovery: f.Discovery, Tool: f.Tool, Command: f.Command}); err != nil {
				return err
			}
			if f.Acknowledge != "" {
				if err := session.send(&relaywire.EngineResult{ID: f.Acknowledge, Handled: true}); err != nil {
					return err
				}
			}
			if stopForSteering {
				return errors.New("relay stop seam")
			}
		case *relaywire.Close:
			pending.Add(1)
			go func() {
				defer pending.Done()
				err := handler.Close(f.Invocation, f.Segment)
				closed := &relaywire.Closed{Invocation: f.Invocation, Segment: f.Segment, Window: f.Window}
				if err != nil {
					closed.Error = err.Error()
				}
				if err = session.send(closed); err != nil {
					if sendErr := session.Fault(f.Invocation, err.Error()); sendErr != nil {
						cancel()
					}
				}
			}()
		case *relaywire.EngineRequest:
			var request struct {
				Segment  string        `json:"segment"`
				Identity bool          `json:"identity"`
				Request  relay.Request `json:"request"`
			}
			if err := json.Unmarshal(f.Request, &request); err != nil {
				return err
			}
			headers := make(http.Header)
			names := make([]string, 0, len(request.Request.Headers))
			for name := range request.Request.Headers {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				for _, value := range request.Request.Headers[name] {
					headers.Add(name, value)
				}
			}
			request.Request.Headers = headers
			pending.Add(1)
			started := make(chan struct{})
			go func() {
				defer pending.Done()
				var err error
				if request.Identity {
					close(started)
					err = handler.Identity(ctx, f.ID)
				} else {
					err = handler.EngineRequestStarted(ctx, request.Segment, request.Request, func() { close(started) })
				}
				cause := ""
				if err != nil {
					cause = err.Error()
				}
				if sendErr := session.send(&relaywire.EngineResult{ID: f.ID, Handled: err == nil, Cause: cause}); sendErr != nil {
					cancel()
				}
			}()
			<-started
		case *relaywire.Playback:
			if err := session.playback(f); err != nil {
				return err
			}
		case *relaywire.Checkpoint:
			pending.Wait()
			if err := handler.Checkpoint(func(unreadable uint64) error {
				session.waitingMu.Lock()
				dropped := session.dropped
				session.waitingMu.Unlock()
				return session.send(&relaywire.CheckpointDone{DroppedPlaybacks: dropped, UnreadableHeaders: unreadable})
			}); err != nil {
				return err
			}
		case *relaywire.Stop:
			stopped = true
		default:
			return errors.New("unexpected relay control frame")
		}
		if err := handler.FatalErr(); err != nil {
			return err
		}
	}
	cancel()
	stopErr := handler.Stop()
	if stopErr != nil {
		stopErr = handler.FatalErr()
	}
	closeErr := server.Close()
	if err := errors.Join(stopErr, closeErr); err != nil {
		return err
	}
	pending.Wait()
	session.waitingMu.Lock()
	dropped := session.dropped
	session.waitingMu.Unlock()
	return session.send(&relaywire.Final{DroppedPlaybacks: dropped, UnreadableHeaders: handler.UnreadableHeaders()})
}
