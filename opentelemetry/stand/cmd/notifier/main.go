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

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"sci-stand/internal/httphelper"
	"sci-stand/internal/otelinit"
)

func main() {
	ctx := context.Background()
	tp, err := otelinit.InitProvider(ctx, "notifier")
	if err != nil {
		log.Fatalf("init otel: %v", err)
	}
	defer func() {
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tp.Shutdown(shutCtx)
	}()

	tracer := otel.Tracer("sci-stand/notifier")
	listenAddr := httphelper.EnvOr("LISTEN_ADDR", ":8080")

	mux := http.NewServeMux()
	mux.HandleFunc("/livez", httphelper.LivezHandler)

	mux.Handle("/notify-sync", httphelper.WrapHandler("GET /notify-sync", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		httphelper.SleepEnvDelay(10)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"notified":"sync"}` + "\n"))
	})))

	// Registered WITHOUT otelhttp so the CONSUMER span starts a new root trace linked to PRODUCER via span links.
	mux.HandleFunc("/notify-async", func(w http.ResponseWriter, r *http.Request) {
		opts := []trace.SpanStartOption{
			trace.WithNewRoot(),
			trace.WithSpanKind(trace.SpanKindConsumer),
			trace.WithAttributes(
				attribute.String("messaging.system", "inmem-bus"),
				attribute.String("messaging.destination.name", "order.created"),
				attribute.String("messaging.operation.type", "receive"),
			),
		}
		if linkSC, ok := httphelper.ExtractLinkSpanContext(r); ok {
			opts = append(opts, trace.WithLinks(trace.Link{
				SpanContext: linkSC,
				Attributes: []attribute.KeyValue{
					attribute.String("link.type", "async-message"),
				},
			}))
		}

		_, sp := tracer.Start(r.Context(), "consume order.created", opts...)
		httphelper.SleepEnvDelay(10)
		sp.SetStatus(codes.Ok, "")
		sp.End()

		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"notified":"async"}` + "\n"))
	})

	srv := &http.Server{Addr: listenAddr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		log.Printf("notifier listening on %s", listenAddr)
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
