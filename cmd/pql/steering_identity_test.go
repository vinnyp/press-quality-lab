package main

import (
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
	"net"
	"testing"
	"time"
)

func TestGatewayExecutableIdentity(t *testing.T) {
	identity, err := steeringHelperIdentity()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"matching", "scripted"} {
		t.Run(name, func(t *testing.T) {
			l, err := gateway.Listen("", gateway.Config{Token: "synthetic", BuildID: identity, Version: 1, FrameBytes: 1024, AcceptTimeout: time.Second, HelloTimeout: time.Second})
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := l.Close(); err != nil {
					t.Error(err)
				}
			}()
			c, err := net.Dial("unix", l.Path())
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := c.Close(); err != nil {
					t.Error(err)
				}
			}()
			hello := identity
			if name == "scripted" {
				hello = "pql"
			}
			if err := gatewaywire.WriteHello(c, gatewaywire.Hello{Token: "synthetic", BuildID: hello, Version: 1}, 1024); err != nil {
				t.Fatal(err)
			}
			accepted, err := l.Accept()
			if name == "matching" {
				if err != nil {
					t.Fatal(err)
				}
				if err := accepted.Close(); err != nil {
					t.Fatal(err)
				}
			} else {
				var failure *gateway.LaunchError
				if !errors.As(err, &failure) || failure.Step != "build" {
					t.Fatalf("expected build refusal: %v", err)
				}
			}
		})
	}
}
