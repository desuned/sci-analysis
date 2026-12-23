package httphelper

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	HeaderLinkTraceID    = "X-Link-Trace-Id"
	HeaderLinkSpanID     = "X-Link-Span-Id"
	HeaderLinkTraceFlags = "X-Link-Trace-Flags"
	HeaderScenario       = "X-Scenario"
	HeaderRunID          = "X-Run-Id"
)

// NewSyncClient returns an HTTP client instrumented with otelhttp for synchronous RPCs.
func NewSyncClient() *http.Client {
	return &http.Client{
		Transport: otelhttp.NewTransport(http.DefaultTransport),
		Timeout:   10 * time.Second,
	}
}

// NewRawClient returns an uninstrumented HTTP client used for async message delivery
// so traceparent is NOT injected as a synchronous parent-child relation.
func NewRawClient() *http.Client {
	return &http.Client{
		Timeout: 5 * time.Second,
	}
}

// WrapHandler wraps an HTTP handler with otelhttp server instrumentation.
func WrapHandler(operation string, h http.Handler) http.Handler {
	return otelhttp.NewHandler(h, operation)
}

// LivezHandler responds 200 OK without tracing (for Docker healthchecks).
func LivezHandler(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok\n"))
}

// ApplyScenarioAttrs attaches app.scenario and app.run_id from request headers to the current span.
func ApplyScenarioAttrs(r *http.Request) {
	span := trace.SpanFromContext(r.Context())
	if !span.SpanContext().IsValid() {
		return
	}
	if sc := r.Header.Get(HeaderScenario); sc != "" {
		span.SetAttributes(attribute.String("app.scenario", sc))
	}
	if runID := r.Header.Get(HeaderRunID); runID != "" {
		span.SetAttributes(attribute.String("app.run_id", runID))
	}
}

// DoSyncGET performs a synchronous traced HTTP GET, forwarding scenario headers.
func DoSyncGET(ctx context.Context, client *http.Client, url string, extraHeaders map[string]string) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, nil, err
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	return resp.StatusCode, body, err
}

// PublishAsync creates a PRODUCER span and dispatches an async HTTP POST in a background goroutine
// carrying X-Link-* headers instead of traceparent, so the consumer creates a new root with a span link.
func PublishAsync(ctx context.Context, tracer trace.Tracer, rawClient *http.Client, targetURL, destination string, payload []byte) {
	_, prodSpan := tracer.Start(ctx, "publish "+destination,
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(
			attribute.String("messaging.system", "inmem-bus"),
			attribute.String("messaging.destination.name", destination),
			attribute.String("messaging.operation.type", "publish"),
		),
	)
	sc := prodSpan.SpanContext()
	prodSpan.SetStatus(codes.Ok, "")
	prodSpan.End()

	go func() {
		reqCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, targetURL, bytes.NewReader(payload))
		if err != nil {
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(HeaderLinkTraceID, sc.TraceID().String())
		req.Header.Set(HeaderLinkSpanID, sc.SpanID().String())
		req.Header.Set(HeaderLinkTraceFlags, fmt.Sprintf("%02x", byte(sc.TraceFlags())))
		resp, err := rawClient.Do(req)
		if err == nil {
			_ = resp.Body.Close()
		}
	}()
}

// ExtractLinkSpanContext parses X-Link-* headers into a remote trace.SpanContext for span links.
func ExtractLinkSpanContext(r *http.Request) (trace.SpanContext, bool) {
	tidStr := r.Header.Get(HeaderLinkTraceID)
	sidStr := r.Header.Get(HeaderLinkSpanID)
	if tidStr == "" || sidStr == "" {
		return trace.SpanContext{}, false
	}
	tid, err := trace.TraceIDFromHex(tidStr)
	if err != nil {
		return trace.SpanContext{}, false
	}
	sid, err := trace.SpanIDFromHex(sidStr)
	if err != nil {
		return trace.SpanContext{}, false
	}
	flags := trace.FlagsSampled
	if fStr := r.Header.Get(HeaderLinkTraceFlags); fStr != "" {
		if parsed, err := strconv.ParseUint(fStr, 16, 8); err == nil {
			flags = trace.TraceFlags(parsed)
		}
	}
	sc := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    tid,
		SpanID:     sid,
		TraceFlags: flags,
		Remote:     true,
	})
	return sc, sc.IsValid()
}

// SleepEnvDelay sleeps for DELAY_MS environment variable if > 0.
func SleepEnvDelay(defaultMS int) {
	ms := defaultMS
	if v := os.Getenv("DELAY_MS"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			ms = parsed
		}
	}
	if ms > 0 {
		time.Sleep(time.Duration(ms) * time.Millisecond)
	}
}

// EnvOr returns environment variable value or fallback.
func EnvOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
