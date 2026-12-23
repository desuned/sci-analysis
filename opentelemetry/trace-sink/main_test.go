package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	coltracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	resourcepb "go.opentelemetry.io/proto/otlp/resource/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/encoding/protojson"
)

func TestExportWritesBothFormats(t *testing.T) {
	dir := t.TempDir()
	sink, err := newTraceSink(dir, formatBoth, false)
	if err != nil {
		t.Fatalf("newTraceSink: %v", err)
	}
	defer func() { _ = sink.Close() }()

	traceID, _ := hex.DecodeString("4bf92f3577b34da6a3ce929d0e0e4736")
	spanID, _ := hex.DecodeString("00f067aa0ba902b7")
	parentID, _ := hex.DecodeString("b7ad6b7169203331")

	req := &coltracepb.ExportTraceServiceRequest{
		ResourceSpans: []*tracepb.ResourceSpans{
			{
				Resource: &resourcepb.Resource{
					Attributes: []*commonpb.KeyValue{
						{Key: "service.name", Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: "orders"}}},
					},
				},
				ScopeSpans: []*tracepb.ScopeSpans{
					{
						Scope: &commonpb.InstrumentationScope{Name: "sci-stand/orders", Version: "0.1.0"},
						Spans: []*tracepb.Span{
							{
								TraceId:           traceID,
								SpanId:            spanID,
								ParentSpanId:      parentID,
								Name:              "publish order.created",
								Kind:              tracepb.Span_SPAN_KIND_PRODUCER,
								StartTimeUnixNano: 1734973200000000000,
								EndTimeUnixNano:   1734973200002500000,
								Status:            &tracepb.Status{Code: tracepb.Status_STATUS_CODE_OK},
							},
						},
					},
				},
			},
		},
	}

	if _, err := sink.Export(context.Background(), req); err != nil {
		t.Fatalf("Export: %v", err)
	}

	// Verify OTLP/JSON has hex IDs and string enum kind
	otlpRaw, err := os.ReadFile(filepath.Join(dir, "traces.otlp.jsonl"))
	if err != nil {
		t.Fatalf("read otlp.jsonl: %v", err)
	}
	var parsed otlpExportRequest
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(otlpRaw))), &parsed); err != nil {
		t.Fatalf("unmarshal otlp json: %v", err)
	}
	sp := parsed.ResourceSpans[0].ScopeSpans[0].Spans[0]
	if sp.TraceID != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Fatalf("unexpected hex traceId: %s", sp.TraceID)
	}
	if sp.Kind != "SPAN_KIND_PRODUCER" {
		t.Fatalf("unexpected kind: %s", sp.Kind)
	}

	// Verify protojson is single-line JSONL and unmarshals back into coltracepb.ExportTraceServiceRequest
	protoRaw, err := os.ReadFile(filepath.Join(dir, "traces.protojson.jsonl"))
	if err != nil {
		t.Fatalf("read protojson.jsonl: %v", err)
	}
	protoLine := strings.TrimSuffix(string(protoRaw), "\n")
	if strings.Contains(protoLine, "\n") {
		t.Fatalf("expected single-line JSONL, got multiline:\n%s", protoLine)
	}
	var decoded coltracepb.ExportTraceServiceRequest
	if err := protojson.Unmarshal([]byte(protoLine), &decoded); err != nil {
		t.Fatalf("protojson.Unmarshal: %v", err)
	}
	if got := hex.EncodeToString(decoded.ResourceSpans[0].ScopeSpans[0].Spans[0].TraceId); got != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Fatalf("decoded protojson traceId mismatch: %s", got)
	}
}
