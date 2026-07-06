package portmux

import "net"

// EmbeddedOpts controls embedded LiveKit startup.
type EmbeddedOpts struct {
	// SkipHTTPListen indicates HTTP is served by the host process.
	SkipHTTPListen bool
	// HTTPListeners supplies external HTTP listeners (optional).
	HTTPListeners []net.Listener
}

// HostMount returns a handler mount prefix suggestion for embedded hosts.
// An empty string means LiveKit owns the root path space.
func HostMount() string {
	return ""
}
