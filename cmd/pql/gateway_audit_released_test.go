//go:build !scripted

package main

import "testing"

func TestGatewayEnvironmentAuditFlag(t *testing.T) { testGatewayEnvironmentAuditFlag(t, false) }
