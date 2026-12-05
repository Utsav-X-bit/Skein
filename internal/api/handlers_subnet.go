package api

import (
	"context"
	"github.com/Utsav-X-bit/skein/internal/subnet"
	"net/http"
)

// SubnetController is separate from GUI so older/mock GUI providers fail closed.
type SubnetController interface {
	SubnetConfig() subnet.Config
	SetSubnetConfig(context.Context, subnet.Config) error
}

func (s *Server) getSubnet(w http.ResponseWriter, r *http.Request) {
	g, ok := s.state.(SubnetController)
	if !ok {
		writeError(w, r, http.StatusNotImplemented, ErrCodeUnsupported, "subnet configuration unavailable", "update the daemon", nil)
		return
	}
	writeJSON(w, http.StatusOK, g.SubnetConfig())
}
func (s *Server) putSubnet(w http.ResponseWriter, r *http.Request) {
	if !s.allowMutation(CallerFrom(r.Context()).ID()) {
		writeError(w, r, http.StatusTooManyRequests, ErrCodeRateLimited, "too many changes", "wait and retry", nil)
		return
	}
	g, ok := s.state.(SubnetController)
	if !ok {
		writeError(w, r, http.StatusNotImplemented, ErrCodeUnsupported, "subnet configuration unavailable", "update the daemon", nil)
		return
	}
	var c subnet.Config
	if !decodeJSON(r, w, &c) {
		return
	}
	if err := g.SetSubnetConfig(r.Context(), c); err != nil {
		writeDaemonError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, ConfigPatchResult{RestartRequired: true, Applied: []string{"subnet"}})
}
