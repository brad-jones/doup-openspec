package src

// GatewaySpec describes the gateway.
type GatewaySpec struct {
	// Spec describes its container, like any other's.
	Spec Spec
	// Alias is the name containers in a sandbox reach the gateway by, eg: "doup-proxy". It must be a DNS label.
	Alias string
}

// Gateway is the runtime's gateway: a started process with a route to the outside network, that joins every sandbox
// created with it. Stopping it doesn't close the sandboxes it joined, but they can't reach anything afterwards.
type Gateway struct {
	*Process
	alias string
}

// Alias is the name containers in a sandbox reach the gateway by.
func (g *Gateway) Alias() string {
	return g.alias
}
