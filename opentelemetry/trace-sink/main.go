package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	coltracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	resourcepb "go.opentelemetry.io/proto/otlp/resource/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/grpc"
	_ "google.golang.org/grpc/encoding/gzip"
	"google.golang.org/protobuf/encoding/protojson"
)

type outputFormat string

const (
	formatBoth      outputFormat = "both"
	formatOTLPJSON  outputFormat = "otlp_json"
	formatProtoJSON outputFormat = "protojson"
)

// traceSink implements coltracepb.TraceServiceServer and writes each incoming
// ExportTraceServiceRequest to human-readable JSONL files.
type traceSink struct {
	coltracepb.UnimplementedTraceServiceServer
	mu         sync.Mutex
	format     outputFormat
	pretty     bool
	otlpFile   *os.File
	protoFile  *os.File
	marshaler  protojson.MarshalOptions
	batchCount uint64
}

func newTraceSink(outputDir string, format outputFormat, pretty bool) (*traceSink, error) {
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return nil, fmt.Errorf("mkdir %s: %w", outputDir, err)
	}

	indent := ""
	if pretty {
		indent = "  "
	}
	sink := &traceSink{
		format: format,
		pretty: pretty,
		marshaler: protojson.MarshalOptions{
			Multiline:       pretty,
			Indent:          indent,
			UseProtoNames:   false, // camelCase matching OTLP/JSON
			UseEnumNumbers:  false, // readable enum names like SPAN_KIND_CLIENT
			EmitUnpopulated: false,
		},
	}

	openFile := func(name string) (*os.File, error) {
		p := filepath.Join(outputDir, name)
		return os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	}

	if format == formatBoth || format == formatOTLPJSON {
		f, err := openFile("traces.otlp.jsonl")
		if err != nil {
			return nil, err
		}
		sink.otlpFile = f
	}
	if format == formatBoth || format == formatProtoJSON {
		f, err := openFile("traces.protojson.jsonl")
		if err != nil {
			if sink.otlpFile != nil {
				_ = sink.otlpFile.Close()
			}
			return nil, err
		}
		sink.protoFile = f
	}

	return sink, nil
}

func (s *traceSink) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var errs []error
	if s.otlpFile != nil {
		errs = append(errs, s.otlpFile.Close())
	}
	if s.protoFile != nil {
		errs = append(errs, s.protoFile.Close())
	}
	return errors.Join(errs...)
}

func (s *traceSink) Export(_ context.Context, req *coltracepb.ExportTraceServiceRequest) (*coltracepb.ExportTraceServiceResponse, error) {
	if req == nil || len(req.GetResourceSpans()) == 0 {
		return &coltracepb.ExportTraceServiceResponse{}, nil
	}

	var otlpBytes []byte
	var protoBytes []byte
	var err error

	if s.otlpFile != nil {
		otlpReq := convertToOTLPJSON(req)
		if s.pretty {
			otlpBytes, err = json.MarshalIndent(otlpReq, "", "  ")
		} else {
			otlpBytes, err = json.Marshal(otlpReq)
		}
		if err != nil {
			return nil, fmt.Errorf("marshal otlp json: %w", err)
		}
	}

	if s.protoFile != nil {
		protoBytes, err = s.marshaler.Marshal(req)
		if err != nil {
			return nil, fmt.Errorf("marshal protojson: %w", err)
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.otlpFile != nil {
		if _, err := s.otlpFile.Write(append(otlpBytes, '\n')); err != nil {
			return nil, fmt.Errorf("write otlp jsonl: %w", err)
		}
	}
	if s.protoFile != nil {
		if _, err := s.protoFile.Write(append(protoBytes, '\n')); err != nil {
			return nil, fmt.Errorf("write protojson jsonl: %w", err)
		}
	}

	s.batchCount++
	return &coltracepb.ExportTraceServiceResponse{}, nil
}

// --- OTLP/JSON representation matching ExportTraceServiceRequest with hex IDs ---

type otlpExportRequest struct {
	ResourceSpans []otlpResourceSpans `json:"resourceSpans"`
}

type otlpResourceSpans struct {
	Resource   *otlpResource   `json:"resource,omitempty"`
	ScopeSpans []otlpScopeSpans `json:"scopeSpans"`
	SchemaURL  string          `json:"schemaUrl,omitempty"`
}

type otlpResource struct {
	Attributes             []otlpKeyValue `json:"attributes,omitempty"`
	DroppedAttributesCount uint32         `json:"droppedAttributesCount,omitempty"`
}

type otlpScopeSpans struct {
	Scope     *otlpScope `json:"scope,omitempty"`
	Spans     []otlpSpan `json:"spans"`
	SchemaURL string     `json:"schemaUrl,omitempty"`
}

type otlpScope struct {
	Name                   string         `json:"name,omitempty"`
	Version                string         `json:"version,omitempty"`
	Attributes             []otlpKeyValue `json:"attributes,omitempty"`
	DroppedAttributesCount uint32         `json:"droppedAttributesCount,omitempty"`
}

type otlpSpan struct {
	TraceID                string         `json:"traceId"`
	SpanID                 string         `json:"spanId"`
	TraceState             string         `json:"traceState,omitempty"`
	ParentSpanID           string         `json:"parentSpanId,omitempty"`
	Flags                  uint32         `json:"flags,omitempty"`
	Name                   string         `json:"name"`
	Kind                   string         `json:"kind"`
	StartTimeUnixNano      uint64         `json:"startTimeUnixNano,string"`
	EndTimeUnixNano        uint64         `json:"endTimeUnixNano,string"`
	Attributes             []otlpKeyValue `json:"attributes,omitempty"`
	DroppedAttributesCount uint32         `json:"droppedAttributesCount,omitempty"`
	Events                 []otlpEvent    `json:"events,omitempty"`
	DroppedEventsCount     uint32         `json:"droppedEventsCount,omitempty"`
	Links                  []otlpLink     `json:"links,omitempty"`
	DroppedLinksCount      uint32         `json:"droppedLinksCount,omitempty"`
	Status                 *otlpStatus    `json:"status,omitempty"`
}

type otlpEvent struct {
	TimeUnixNano           uint64         `json:"timeUnixNano,string"`
	Name                   string         `json:"name"`
	Attributes             []otlpKeyValue `json:"attributes,omitempty"`
	DroppedAttributesCount uint32         `json:"droppedAttributesCount,omitempty"`
}

type otlpLink struct {
	TraceID                string         `json:"traceId"`
	SpanID                 string         `json:"spanId"`
	TraceState             string         `json:"traceState,omitempty"`
	Attributes             []otlpKeyValue `json:"attributes,omitempty"`
	DroppedAttributesCount uint32         `json:"droppedAttributesCount,omitempty"`
	Flags                  uint32         `json:"flags,omitempty"`
}

type otlpStatus struct {
	Message string `json:"message,omitempty"`
	Code    string `json:"code"`
}

type otlpKeyValue struct {
	Key   string       `json:"key"`
	Value otlpAnyValue `json:"value"`
}

type otlpAnyValue struct {
	StringValue *string        `json:"stringValue,omitempty"`
	BoolValue   *bool          `json:"boolValue,omitempty"`
	IntValue    *int64         `json:"intValue,string,omitempty"`
	DoubleValue *float64       `json:"doubleValue,omitempty"`
	ArrayValue  *otlpArrayVal  `json:"arrayValue,omitempty"`
	KvlistValue *otlpKvlistVal `json:"kvlistValue,omitempty"`
	BytesValue  []byte         `json:"bytesValue,omitempty"`
}

type otlpArrayVal struct {
	Values []otlpAnyValue `json:"values"`
}

type otlpKvlistVal struct {
	Values []otlpKeyValue `json:"values"`
}

func convertToOTLPJSON(req *coltracepb.ExportTraceServiceRequest) otlpExportRequest {
	out := otlpExportRequest{
		ResourceSpans: make([]otlpResourceSpans, 0, len(req.GetResourceSpans())),
	}
	for _, rs := range req.GetResourceSpans() {
		ors := otlpResourceSpans{
			Resource:   convertResource(rs.GetResource()),
			ScopeSpans: make([]otlpScopeSpans, 0, len(rs.GetScopeSpans())),
			SchemaURL:  rs.GetSchemaUrl(),
		}
		for _, ss := range rs.GetScopeSpans() {
			oss := otlpScopeSpans{
				Scope:     convertScope(ss.GetScope()),
				Spans:     make([]otlpSpan, 0, len(ss.GetSpans())),
				SchemaURL: ss.GetSchemaUrl(),
			}
			for _, sp := range ss.GetSpans() {
				oss.Spans = append(oss.Spans, convertSpan(sp))
			}
			ors.ScopeSpans = append(ors.ScopeSpans, oss)
		}
		out.ResourceSpans = append(out.ResourceSpans, ors)
	}
	return out
}

func convertResource(r *resourcepb.Resource) *otlpResource {
	if r == nil {
		return nil
	}
	return &otlpResource{
		Attributes:             convertKVs(r.GetAttributes()),
		DroppedAttributesCount: r.GetDroppedAttributesCount(),
	}
}

func convertScope(s *commonpb.InstrumentationScope) *otlpScope {
	if s == nil {
		return nil
	}
	return &otlpScope{
		Name:                   s.GetName(),
		Version:                s.GetVersion(),
		Attributes:             convertKVs(s.GetAttributes()),
		DroppedAttributesCount: s.GetDroppedAttributesCount(),
	}
}

func convertSpan(sp *tracepb.Span) otlpSpan {
	os := otlpSpan{
		TraceID:                hex.EncodeToString(sp.GetTraceId()),
		SpanID:                 hex.EncodeToString(sp.GetSpanId()),
		TraceState:             sp.GetTraceState(),
		ParentSpanID:           hex.EncodeToString(sp.GetParentSpanId()),
		Flags:                  sp.GetFlags(),
		Name:                   sp.GetName(),
		Kind:                   sp.GetKind().String(),
		StartTimeUnixNano:      sp.GetStartTimeUnixNano(),
		EndTimeUnixNano:        sp.GetEndTimeUnixNano(),
		Attributes:             convertKVs(sp.GetAttributes()),
		DroppedAttributesCount: sp.GetDroppedAttributesCount(),
		DroppedEventsCount:     sp.GetDroppedEventsCount(),
		DroppedLinksCount:      sp.GetDroppedLinksCount(),
	}
	for _, ev := range sp.GetEvents() {
		os.Events = append(os.Events, otlpEvent{
			TimeUnixNano:           ev.GetTimeUnixNano(),
			Name:                   ev.GetName(),
			Attributes:             convertKVs(ev.GetAttributes()),
			DroppedAttributesCount: ev.GetDroppedAttributesCount(),
		})
	}
	for _, lk := range sp.GetLinks() {
		os.Links = append(os.Links, otlpLink{
			TraceID:                hex.EncodeToString(lk.GetTraceId()),
			SpanID:                 hex.EncodeToString(lk.GetSpanId()),
			TraceState:             lk.GetTraceState(),
			Attributes:             convertKVs(lk.GetAttributes()),
			DroppedAttributesCount: lk.GetDroppedAttributesCount(),
			Flags:                  lk.GetFlags(),
		})
	}
	if st := sp.GetStatus(); st != nil {
		os.Status = &otlpStatus{
			Message: st.GetMessage(),
			Code:    st.GetCode().String(),
		}
	}
	return os
}

func convertKVs(kvs []*commonpb.KeyValue) []otlpKeyValue {
	if len(kvs) == 0 {
		return nil
	}
	out := make([]otlpKeyValue, 0, len(kvs))
	for _, kv := range kvs {
		out = append(out, otlpKeyValue{
			Key:   kv.GetKey(),
			Value: convertAnyValue(kv.GetValue()),
		})
	}
	return out
}

func convertAnyValue(v *commonpb.AnyValue) otlpAnyValue {
	if v == nil {
		return otlpAnyValue{}
	}
	switch val := v.Value.(type) {
	case *commonpb.AnyValue_StringValue:
		s := val.StringValue
		return otlpAnyValue{StringValue: &s}
	case *commonpb.AnyValue_BoolValue:
		b := val.BoolValue
		return otlpAnyValue{BoolValue: &b}
	case *commonpb.AnyValue_IntValue:
		i := val.IntValue
		return otlpAnyValue{IntValue: &i}
	case *commonpb.AnyValue_DoubleValue:
		d := val.DoubleValue
		return otlpAnyValue{DoubleValue: &d}
	case *commonpb.AnyValue_BytesValue:
		return otlpAnyValue{BytesValue: val.BytesValue}
	case *commonpb.AnyValue_ArrayValue:
		arr := &otlpArrayVal{Values: make([]otlpAnyValue, 0, len(val.ArrayValue.GetValues()))}
		for _, item := range val.ArrayValue.GetValues() {
			arr.Values = append(arr.Values, convertAnyValue(item))
		}
		return otlpAnyValue{ArrayValue: arr}
	case *commonpb.AnyValue_KvlistValue:
		return otlpAnyValue{KvlistValue: &otlpKvlistVal{Values: convertKVs(val.KvlistValue.GetValues())}}
	default:
		return otlpAnyValue{}
	}
}

func parseOutputFormat(v string) (outputFormat, error) {
	switch outputFormat(strings.ToLower(strings.TrimSpace(v))) {
	case "", formatBoth:
		return formatBoth, nil
	case formatOTLPJSON:
		return formatOTLPJSON, nil
	case formatProtoJSON:
		return formatProtoJSON, nil
	default:
		return "", fmt.Errorf("invalid OUTPUT_FORMAT %q (want both|otlp_json|protojson)", v)
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	grpcAddr := envOr("GRPC_ADDR", ":4317")
	healthAddr := envOr("HEALTH_ADDR", ":8081")
	outputDir := envOr("OUTPUT_DIR", "/output")
	pretty := strings.EqualFold(envOr("PRETTY", "false"), "true")

	format, err := parseOutputFormat(envOr("OUTPUT_FORMAT", "both"))
	if err != nil {
		log.Fatal(err)
	}

	sink, err := newTraceSink(outputDir, format, pretty)
	if err != nil {
		log.Fatalf("init trace-sink: %v", err)
	}
	defer func() { _ = sink.Close() }()

	lis, err := net.Listen("tcp", grpcAddr)
	if err != nil {
		log.Fatalf("listen %s: %v", grpcAddr, err)
	}

	grpcServer := grpc.NewServer()
	coltracepb.RegisterTraceServiceServer(grpcServer, sink)

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	healthServer := &http.Server{Addr: healthAddr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}

	go func() {
		log.Printf("trace-sink health listening on %s", healthAddr)
		if err := healthServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("health server error: %v", err)
		}
	}()

	go func() {
		log.Printf("trace-sink gRPC listening on %s (format=%s, dir=%s)", grpcAddr, format, outputDir)
		if err := grpcServer.Serve(lis); err != nil {
			log.Printf("grpc server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	log.Println("shutting down trace-sink...")
	grpcServer.GracefulStop()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = healthServer.Shutdown(ctx)
}
