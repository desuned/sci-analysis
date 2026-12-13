package server

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestIsRun(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		server *Server
		want   bool
	}{
		{
			name:   "без http сервера возвращает false",
			server: &Server{},
			want:   false,
		},
		{
			name: "с инициализированным http сервером возвращает true",
			server: &Server{
				httpServer: &http.Server{},
			},
			want: true,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.server.IsRun(); got != tt.want {
				t.Fatalf("IsRun() = %v, ожидали %v", got, tt.want)
			}
		})
	}
}

func TestRun(t *testing.T) {
	t.Parallel()

	handler := http.NewServeMux()
	server := NewServer("invalid", handler, 3, 5)

	err := server.Run()
	if err == nil {
		t.Fatal("Run() вернул nil, ожидали ошибку для невалидного порта")
	}
	if server.httpServer == nil {
		t.Fatal("Run() не инициализировал внутренний httpServer")
	}
	if server.httpServer.Addr != ":invalid" {
		t.Fatalf("Addr = %q, ожидали %q", server.httpServer.Addr, ":invalid")
	}
	if server.httpServer.Handler != handler {
		t.Fatal("Run() сохранил неожиданный handler")
	}
	if server.httpServer.MaxHeaderBytes != 1<<20 {
		t.Fatalf("MaxHeaderBytes = %d, ожидали %d", server.httpServer.MaxHeaderBytes, 1<<20)
	}
	if server.httpServer.ReadTimeout != 3*time.Second {
		t.Fatalf("ReadTimeoutSec = %v, ожидали %v", server.httpServer.ReadTimeout, 3*time.Second)
	}
	if server.httpServer.WriteTimeout != 5*time.Second {
		t.Fatalf("WriteTimeoutSec = %v, ожидали %v", server.httpServer.WriteTimeout, 5*time.Second)
	}
}

func TestRunTLS(t *testing.T) {
	t.Parallel()

	handler := http.NewServeMux()
	server := NewServer("invalid", handler, 7, 11)

	err := server.RunTLS("cert.pem", "key.pem")
	if err == nil {
		t.Fatal("RunTLS() вернул nil, ожидали ошибку для невалидного порта")
	}
	if server.httpServer == nil {
		t.Fatal("RunTLS() не инициализировал внутренний httpServer")
	}
	if server.httpServer.Addr != ":invalid" {
		t.Fatalf("Addr = %q, ожидали %q", server.httpServer.Addr, ":invalid")
	}
	if server.httpServer.Handler != handler {
		t.Fatal("RunTLS() сохранил неожиданный handler")
	}
	if server.httpServer.MaxHeaderBytes != 1<<20 {
		t.Fatalf("MaxHeaderBytes = %d, ожидали %d", server.httpServer.MaxHeaderBytes, 1<<20)
	}
	if server.httpServer.ReadTimeout != 7*time.Second {
		t.Fatalf("ReadTimeoutSec = %v, ожидали %v", server.httpServer.ReadTimeout, 7*time.Second)
	}
	if server.httpServer.WriteTimeout != 11*time.Second {
		t.Fatalf("WriteTimeoutSec = %v, ожидали %v", server.httpServer.WriteTimeout, 11*time.Second)
	}
}

func TestShutdown(t *testing.T) {
	t.Parallel()

	t.Run("без запущенного сервера возвращает nil", func(t *testing.T) {
		t.Parallel()

		server := &Server{}
		if err := server.Shutdown(context.Background()); err != nil {
			t.Fatalf("Shutdown() вернул ошибку = %v", err)
		}
	})

	t.Run("с инициализированным http сервером завершение проходит без ошибки", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		server := &Server{
			httpServer: &http.Server{
				Handler: http.NewServeMux(),
			},
		}

		if err := server.Shutdown(ctx); err != nil {
			t.Fatalf("Shutdown() вернул ошибку = %v", err)
		}
	})
}
