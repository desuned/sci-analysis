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
	tp, err := otelinit.InitProvider(ctx, "billing")
	if err != nil {
		log.Fatalf("init otel: %v", err)
	}
	defer func() {
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tp.Shutdown(shutCtx)
	}()

	client := httphelper.NewSyncClient()
	pricingURL := httphelper.EnvOr("PRICING_URL", "http://pricing:8080")
	ordersURL := httphelper.EnvOr("ORDERS_URL", "http://orders:8080")
	listenAddr := httphelper.EnvOr("LISTEN_ADDR", ":8080")

	mux := http.NewServeMux()
	mux.HandleFunc("/livez", httphelper.LivezHandler)
	mux.Handle("/bill", httphelper.WrapHandler("GET /bill", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Intentional bottleneck latency
		httphelper.SleepEnvDelay(120)

		if _, _, err := httphelper.DoSyncGET(r.Context(), client, pricingURL+"/price", nil); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}

		// Controlled cycle: billing -> orders (hop=1)
		if r.URL.Query().Get("cycle") == "1" && r.Header.Get("X-Cycle-Hop") == "0" {
			if _, _, err := httphelper.DoSyncGET(r.Context(), client, ordersURL+"/order?cycle=1", map[string]string{
				"X-Cycle-Hop": "1",
			}); err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"billed":true}` + "\n"))
	})))

	srv := &http.Server{Addr: listenAddr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		log.Printf("billing listening on %s", listenAddr)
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
