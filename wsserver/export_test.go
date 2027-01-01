package wsserver

import "context"

// StopHub exposes the Fx stop hook to the external tests.
func StopHub(h *Hub) func(context.Context) error { return h.stop }
