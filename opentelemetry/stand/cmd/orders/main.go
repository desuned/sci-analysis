package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"sci-stand/internal/httphelper"
	"sci-stand/internal/otelinit"
)

func main() {
	ctx := context.Background()
	tp, err := otelinit.InitProvider(ctx, "orders")
	if err != nil {
		log.Fatalf("init otel: %v", err)
	}
	defer func() {
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tp.Shutdown(shutCtx)
	}()

	tracer := otel.Tracer("sci-stand/orders")
	syncClient := httphelper.NewSyncClient()
	rawClient := httphelper.NewRawClient()

	pricingURL := httphelper.EnvOr("PRICING_URL", "http://pricing:8080")
	billingURL := httphelper.EnvOr("BILLING_URL", "http://billing:8080")
	notifierURL := httphelper.EnvOr("NOTIFIER_URL", "http://notifier:8080")
	listenAddr := httphelper.EnvOr("LISTEN_ADDR", ":8080")
	defaultAsyncRatio := 0.5
	if v, err := strconv.ParseFloat(httphelper.EnvOr("ASYNC_RATIO", "0.5"), 64); err == nil {
		defaultAsyncRatio = v
	}

	var notifySeq atomic.Uint64

	mux := http.NewServeMux()
	mux.HandleFunc("/livez", httphelper.LivezHandler)

	mux.Handle("/order", httphelper.WrapHandler("GET /order", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sp := trace.SpanFromContext(r.Context())
		if lid := r.Header.Get("X-Logical-Request-Id"); lid != "" {
			sp.SetAttributes(attribute.String("app.logical_request_id", lid))
		}
		if att := r.Header.Get("X-Retry-Attempt"); att != "" {
			if n, err := strconv.Atoi(att); err == nil {
				sp.SetAttributes(attribute.Int("retry.attempt", n))
			}
		}

		q := r.URL.Query()
		retryMode := q.Get("retry") == "1"
		cycleMode := q.Get("cycle") == "1"
		cycleHop := r.Header.Get("X-Cycle-Hop")

		// Simulate transient 503 on attempt 1 when retry=1
		if retryMode && r.Header.Get("X-Retry-Attempt") != "2" {
			sp.SetStatus(codes.Error, "simulated transient failure")
			http.Error(w, "transient error", http.StatusServiceUnavailable)
			return
		}

		// If returning from billing in a cycle (hop=1), finish cleanly to prevent infinite loop.
		if cycleMode && cycleHop == "1" {
			time.Sleep(5 * time.Millisecond)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"order":"cycle-ack"}` + "\n"))
			return
		}

		if _, _, err := httphelper.DoSyncGET(r.Context(), syncClient, pricingURL+"/price", nil); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}

		billTarget := billingURL + "/bill"
		billHdrs := map[string]string{}
		if cycleMode {
			billTarget += "?cycle=1"
			billHdrs["X-Cycle-Hop"] = "0"
		}
		if _, _, err := httphelper.DoSyncGET(r.Context(), syncClient, billTarget, billHdrs); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}

		ratio := defaultAsyncRatio
		if v := q.Get("async_ratio"); v != "" {
			if parsed, err := strconv.ParseFloat(v, 64); err == nil {
				ratio = parsed
			}
		}

		// Deterministic spread for mixed sync/async edge orders -> notifier
		slot := float64(notifySeq.Add(1)%100) / 100.0
		if slot < ratio {
			httphelper.PublishAsync(r.Context(), tracer, rawClient, notifierURL+"/notify-async", "order.created", []byte(`{"event":"order.created"}`))
		} else {
			if _, _, err := httphelper.DoSyncGET(r.Context(), syncClient, notifierURL+"/notify-sync", nil); err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"order":"ok"}` + "\n"))
	})))

	srv := &http.Server{Addr: listenAddr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		log.Printf("orders listening on %s", listenAddr)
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
