package httphelper

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"go.opentelemetry.io/otel/trace"
)

func TestExtractLinkSpanContext(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/notify-async", nil)
	req.Header.Set(HeaderLinkTraceID, "4bf92f3577b34da6a3ce929d0e0e4736")
	req.Header.Set(HeaderLinkSpanID, "00f067aa0ba902b7")
	req.Header.Set(HeaderLinkTraceFlags, "01")

	sc, ok := ExtractLinkSpanContext(req)
	if !ok {
		t.Fatal("expected valid SpanContext")
	}
	if sc.TraceID().String() != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Fatalf("unexpected traceId: %s", sc.TraceID())
	}
	if sc.SpanID().String() != "00f067aa0ba902b7" {
		t.Fatalf("unexpected spanId: %s", sc.SpanID())
	}
	if sc.TraceFlags() != trace.FlagsSampled {
		t.Fatalf("unexpected flags: %v", sc.TraceFlags())
	}
	if !sc.IsRemote() {
		t.Fatal("expected remote SpanContext")
	}
}

func TestExtractLinkSpanContext_Missing(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/notify-async", nil)
	if _, ok := ExtractLinkSpanContext(req); ok {
		t.Fatal("expected false for missing headers")
	}
}
