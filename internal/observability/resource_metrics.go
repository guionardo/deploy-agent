package observability

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/guionardo/go/processmetrics"
	"go.opentelemetry.io/otel/attribute"
	otlpm "go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
)

// ResourceMetrics exports bounded process metrics for one application setup.
type ResourceMetrics struct {
	provider      *sdkmetric.MeterProvider
	cpuPercent    metric.Float64Gauge
	memoryBytes   metric.Int64Gauge
	memoryPercent metric.Float64Gauge
	uptimeSeconds metric.Float64Gauge
	restarts      metric.Int64Gauge
}

// NewResourceMetrics creates a metric exporter for a local OTLP endpoint.
func NewResourceMetrics(endpoint string) (*ResourceMetrics, error) {
	exporter, err := otlpm.New(context.Background(),
		otlpm.WithEndpointURL(strings.TrimRight(endpoint, "/")+"/v1/metrics"),
		otlpm.WithTimeout(2*time.Second),
	)
	if err != nil {
		return nil, fmt.Errorf("resource metrics exporter: %w", err)
	}
	provider := sdkmetric.NewMeterProvider(
		sdkmetric.WithResource(resource.NewWithAttributes("", attribute.String("service.name", "deploy-agent"))),
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(exporter, sdkmetric.WithInterval(time.Second))),
	)
	meter := provider.Meter("deploy-agent")
	cpuPercent, err := meter.Float64Gauge("deploy_agent.application.cpu.percent")
	if err != nil {
		return nil, err
	}
	memoryBytes, err := meter.Int64Gauge("deploy_agent.application.memory.rss.bytes")
	if err != nil {
		return nil, err
	}
	memoryPercent, err := meter.Float64Gauge("deploy_agent.application.memory.percent")
	if err != nil {
		return nil, err
	}
	uptimeSeconds, err := meter.Float64Gauge("deploy_agent.application.uptime.seconds")
	if err != nil {
		return nil, err
	}
	restarts, err := meter.Int64Gauge("deploy_agent.application.restart.count")
	if err != nil {
		return nil, err
	}
	return &ResourceMetrics{
		provider:      provider,
		cpuPercent:    cpuPercent,
		memoryBytes:   memoryBytes,
		memoryPercent: memoryPercent,
		uptimeSeconds: uptimeSeconds,
		restarts:      restarts,
	}, nil
}

// Record publishes one process sample without waiting for export.
func (m *ResourceMetrics) Record(ctx context.Context, sample processmetrics.Sample, setup string, uptime time.Duration, restartCount int) {
	if m == nil {
		return
	}
	labels := metric.WithAttributes(
		attribute.String("deploy_agent.setup", setup),
		attribute.Int64("process.pid", int64(sample.PID)),
	)
	m.cpuPercent.Record(ctx, sample.CPUPercent, labels)
	m.memoryBytes.Record(ctx, int64(sample.MemoryBytes), labels)
	m.memoryPercent.Record(ctx, float64(sample.MemoryPercent), labels)
	m.uptimeSeconds.Record(ctx, uptime.Seconds(), labels)
	m.restarts.Record(ctx, int64(restartCount), labels)
}

// Shutdown flushes resource metrics.
func (m *ResourceMetrics) Shutdown(ctx context.Context) error {
	if m == nil || m.provider == nil {
		return nil
	}
	return m.provider.Shutdown(ctx)
}
