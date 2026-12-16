//go:build !scripted && !steering_probe

package main

import "testing"

func TestGatewayEnvironmentAuditFlag(t *testing.T) { testGatewayEnvironmentAuditFlag(t, false) }
