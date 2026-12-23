package otelinit

import (
	"context"
	"fmt"
	"os"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.30.0"
)

// InitProvider initializes a global TracerProvider with AlwaysSample and OTLP gRPC export.
func InitProvider(ctx context.Context, serviceName string) (*sdktrace.TracerProvider, error) {
	res := resource.NewSchemaless(
		semconv.ServiceName(serviceName),
		semconv.ServiceVersion("0.1.0"),
	)
	tp, err := NewProviderWithResource(ctx, res)
	if err != nil {
		return nil, err
	}
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))
	return tp, nil
}

// NewProviderWithResource creates an isolated TracerProvider (without touching the global one).
// Used by noise_no_service to emit spans with missing or unknown_service resources.
func NewProviderWithResource(ctx context.Context, res *resource.Resource) (*sdktrace.TracerProvider, error) {
	endpoint := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	if endpoint == "" {
		endpoint = "otel-collector:4317"
	}

	exp, err := otlptracegrpc.New(ctx,
		otlptracegrpc.WithEndpoint(endpoint),
		otlptracegrpc.WithInsecure(),
	)
	if err != nil {
		return nil, fmt.Errorf("create otlp trace exporter: %w", err)
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exp),
		sdktrace.WithSampler(sdktrace.AlwaysSample()),
		sdktrace.WithResource(res),
	)
	return tp, nil
}

// EmptyResource returns a resource without service.name or any other attributes.
func EmptyResource() *resource.Resource {
	return resource.NewSchemaless()
}

// UnknownServiceResource returns a resource mimicking OTel SDK default when service.name is omitted.
func UnknownServiceResource(binaryName string) *resource.Resource {
	return resource.NewSchemaless(
		semconv.ServiceName("unknown_service:" + binaryName),
	)
}
