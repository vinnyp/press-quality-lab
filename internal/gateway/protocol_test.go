package gateway

import "testing"

func TestGatewayProtocol(t *testing.T) {
	t.Run("methods_and_discovery", TestServerMethods)
	t.Run("invalid_requests_and_id_types", TestServerInvalidRequests)
	t.Run("string_id_and_frozen_list", TestServerMaskingAndFrozenTools)
}
