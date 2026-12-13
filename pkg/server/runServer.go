package server

import (
	"net/http"
	"time"
)

func NewServer(port string, handler http.Handler, readTimeout, writeTimeout int) *Server {
	return &Server{
		httpServer: &http.Server{
			Addr:           ":" + port,
			Handler:        handler,
			MaxHeaderBytes: 1 << 20,
			ReadTimeout:    time.Duration(readTimeout) * time.Second,
			WriteTimeout:   time.Duration(writeTimeout) * time.Second,
		},
	}
}

func (server *Server) Run() error {
	return server.httpServer.ListenAndServe()
}

func (server *Server) RunTLS(certFilePath, keyFilePath string) error {
	return server.httpServer.ListenAndServeTLS(certFilePath, keyFilePath)
}
