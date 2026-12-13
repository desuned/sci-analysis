package server

import (
	"context"
)

func (server *Server) Shutdown(ctx context.Context) error {
	if server.IsRun() {
		return server.httpServer.Shutdown(ctx)
	}
	return nil
}
