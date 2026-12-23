package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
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

func randomTraceContext() trace.SpanContext {
	var tid trace.TraceID
	var sid trace.SpanID
	_, _ = rand.Read(tid[:])
	_, _ = rand.Read(sid[:])
	return trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    tid,
		SpanID:     sid,
		TraceFlags: trace.FlagsSampled,
		Remote:     true,
	})
}

func main() {
	ctx := context.Background()
	tp, err := otelinit.InitProvider(ctx, "gateway")
	if err != nil {
		log.Fatalf("init otel: %v", err)
	}
	defer func() {
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tp.Shutdown(shutCtx)
	}()

	missingTP, err := otelinit.NewProviderWithResource(ctx, otelinit.EmptyResource())
	if err != nil {
		log.Fatalf("init missing resource provider: %v", err)
	}
	defer func() {
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = missingTP.Shutdown(shutCtx)
	}()

	unknownTP, err := otelinit.NewProviderWithResource(ctx, otelinit.UnknownServiceResource("gateway"))
	if err != nil {
		log.Fatalf("init unknown_service provider: %v", err)
	}
	defer func() {
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = unknownTP.Shutdown(shutCtx)
	}()

	tracer := otel.Tracer("sci-stand/gateway")
	missingTracer := missingTP.Tracer("sci-stand/anonymous")
	unknownTracer := unknownTP.Tracer("sci-stand/anonymous")

	client := httphelper.NewSyncClient()
	ordersURL := httphelper.EnvOr("ORDERS_URL", "http://orders:8080")
	pricingURL := httphelper.EnvOr("PRICING_URL", "http://pricing:8080")
	selfURL := httphelper.EnvOr("SELF_URL", "http://gateway:8080")
	listenAddr := httphelper.EnvOr("LISTEN_ADDR", ":8080")

	var reqSeq atomic.Uint64

	mux := http.NewServeMux()
	mux.HandleFunc("/livez", httphelper.LivezHandler)

	mux.Handle("/health", httphelper.WrapHandler("GET /health", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httphelper.ApplyScenarioAttrs(r)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}` + "\n"))
	})))

	mux.Handle("/checkout", httphelper.WrapHandler("GET /checkout", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httphelper.ApplyScenarioAttrs(r)
		q := r.URL.Query()
		retryMode := q.Get("retry") == "1"
		cycleMode := q.Get("cycle") == "1"
		asyncRatio := q.Get("async_ratio")

		logicalID := fmt.Sprintf("req-%d", reqSeq.Add(1))
		trace.SpanFromContext(r.Context()).SetAttributes(attribute.String("app.logical_request_id", logicalID))

		// Sync call to pricing (hub fan-in)
		if _, _, err := httphelper.DoSyncGET(r.Context(), client, pricingURL+"/price", nil); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}

		// Sync call to orders (with optional retry scenario)
		target := ordersURL + "/order?"
		if retryMode {
			target += "retry=1&"
		}
		if cycleMode {
			target += "cycle=1&"
		}
		if asyncRatio != "" {
			target += "async_ratio=" + asyncRatio + "&"
		}

		maxAttempts := 1
		if retryMode {
			maxAttempts = 2
		}

		var status int
		for attempt := 1; attempt <= maxAttempts; attempt++ {
			hdrs := map[string]string{
				"X-Logical-Request-Id": logicalID,
				"X-Retry-Attempt":      fmt.Sprintf("%d", attempt),
			}
			if cycleMode {
				hdrs["X-Cycle-Hop"] = "0"
			}
			status, _, err = httphelper.DoSyncGET(r.Context(), client, target, hdrs)
			if err == nil && status < 500 {
				break
			}
		}
		if err != nil || status >= 500 {
			http.Error(w, "orders failed", http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"checked_out"}` + "\n"))
	})))

	mux.Handle("/self", httphelper.WrapHandler("GET /self", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httphelper.ApplyScenarioAttrs(r)
		_, intSpan := tracer.Start(r.Context(), "gateway.internal-prep", trace.WithSpanKind(trace.SpanKindInternal))
		time.Sleep(2 * time.Millisecond)
		intSpan.End()

		status, body, err := httphelper.DoSyncGET(r.Context(), client, selfURL+"/self-target", nil)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		w.WriteHeader(status)
		_, _ = w.Write(body)
	})))

	mux.Handle("/self-target", httphelper.WrapHandler("GET /self-target", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"self":"ok"}` + "\n"))
	})))

	// Registered WITHOUT otelhttp middleware so the trace has ONLY SPAN_KIND_INTERNAL spans.
	mux.HandleFunc("/noise/internal", func(w http.ResponseWriter, r *http.Request) {
		ctx, root := tracer.Start(r.Context(), "internal.root", trace.WithSpanKind(trace.SpanKindInternal))
		if sc := r.Header.Get(httphelper.HeaderScenario); sc != "" {
			root.SetAttributes(attribute.String("app.scenario", sc))
		}
		if runID := r.Header.Get(httphelper.HeaderRunID); runID != "" {
			root.SetAttributes(attribute.String("app.run_id", runID))
		}

		_, c1 := tracer.Start(ctx, "internal.validate", trace.WithSpanKind(trace.SpanKindInternal))
		time.Sleep(2 * time.Millisecond)
		c1.End()

		_, c2 := tracer.Start(ctx, "internal.cache-lookup", trace.WithSpanKind(trace.SpanKindInternal))
		time.Sleep(2 * time.Millisecond)
		c2.End()

		root.End()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"noise":"internal"}` + "\n"))
	})

	// Registered WITHOUT otelhttp middleware so parentSpanId points to a non-existent remote parent.
	mux.HandleFunc("/noise/orphan", func(w http.ResponseWriter, r *http.Request) {
		fakeParent := randomTraceContext()
		parentCtx := trace.ContextWithRemoteSpanContext(r.Context(), fakeParent)
		_, sp := tracer.Start(parentCtx, "GET /noise/orphan", trace.WithSpanKind(trace.SpanKindServer))
		if sc := r.Header.Get(httphelper.HeaderScenario); sc != "" {
			sp.SetAttributes(attribute.String("app.scenario", sc))
		}
		if runID := r.Header.Get(httphelper.HeaderRunID); runID != "" {
			sp.SetAttributes(attribute.String("app.run_id", runID))
		}
		time.Sleep(3 * time.Millisecond)
		sp.SetStatus(codes.Ok, "")
		sp.End()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"noise":"orphan"}` + "\n"))
	})

	mux.Handle("/noise/no-service", httphelper.WrapHandler("GET /noise/no-service", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httphelper.ApplyScenarioAttrs(r)
		variant := r.URL.Query().Get("variant")
		if variant == "" {
			variant = "missing"
		}

		clientCtx, clientSpan := tracer.Start(r.Context(), "call anonymous-service",
			trace.WithSpanKind(trace.SpanKindClient),
			trace.WithAttributes(attribute.String("app.noise_variant", variant)),
		)

		var anonTracer trace.Tracer
		if variant == "unknown_service" {
			anonTracer = unknownTracer
		} else {
			anonTracer = missingTracer
		}

		_, srvSpan := anonTracer.Start(clientCtx, "GET /anonymous",
			trace.WithSpanKind(trace.SpanKindServer),
			trace.WithAttributes(attribute.String("app.noise_variant", variant)),
		)
		time.Sleep(3 * time.Millisecond)
		srvSpan.SetStatus(codes.Ok, "")
		srvSpan.End()

		clientSpan.SetStatus(codes.Ok, "")
		clientSpan.End()

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"noise":"no-service"}` + "\n"))
	})))

	srv := &http.Server{Addr: listenAddr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		log.Printf("gateway listening on %s", listenAddr)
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
