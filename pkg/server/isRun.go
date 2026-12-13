package server

func (server *Server) IsRun() bool {
	return server.httpServer != nil
}
