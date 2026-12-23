package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"sci-stand/internal/httphelper"
	"sci-stand/internal/otelinit"
)

func main() {
	ctx := context.Background()
	tp, err := otelinit.InitProvider(ctx, "pricing")
	if err != nil {
		log.Fatalf("init otel: %v", err)
	}
	defer func() {
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tp.Shutdown(shutCtx)
	}()

	listenAddr := httphelper.EnvOr("LISTEN_ADDR", ":8080")
	mux := http.NewServeMux()
	mux.HandleFunc("/livez", httphelper.LivezHandler)
	mux.Handle("/price", httphelper.WrapHandler("GET /price", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		httphelper.SleepEnvDelay(5)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"price":42.0}` + "\n"))
	})))

	srv := &http.Server{Addr: listenAddr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		log.Printf("pricing listening on %s", listenAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutCtx)
}
