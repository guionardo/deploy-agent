package observability

import (
	"context"
	"time"

	"go.opentelemetry.io/otel/attribute"
	otlploghttp "go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	otellog "go.opentelemetry.io/otel/log"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
)

// Publisher sends sanitized lifecycle events asynchronously to an OTLP/HTTP endpoint.
type Publisher struct {
	provider *sdklog.LoggerProvider
	logger   otellog.Logger
}

func New(endpoint string) (*Publisher, error) {
	exporter, err := otlploghttp.New(context.Background(),
		otlploghttp.WithEndpointURL(endpoint),
		otlploghttp.WithTimeout(2*time.Second),
	)
	if err != nil {
		return nil, err
	}
	provider := sdklog.NewLoggerProvider(
		sdklog.WithResource(resource.NewWithAttributes("", attribute.String("service.name", "deploy-agent"))),
		sdklog.WithProcessor(sdklog.NewBatchProcessor(exporter,
			sdklog.WithMaxQueueSize(256),
			sdklog.WithExportMaxBatchSize(64),
			sdklog.WithExportInterval(time.Second),
			sdklog.WithExportTimeout(2*time.Second),
		)),
	)
	return &Publisher{provider: provider, logger: provider.Logger("deploy-agent")}, nil
}

// Publish never waits for network I/O; the SDK drops records when its bounded queue is full.
func (p *Publisher) Publish(kind, setup string, body []byte) {
	var record otellog.Record
	record.SetEventName(kind)
	record.SetBody(attribute.StringValue(string(body)))
	record.AddAttributes(attribute.String("deploy_agent.setup", setup))
	p.logger.Emit(context.Background(), record)
}

func (p *Publisher) Shutdown(ctx context.Context) error {
	return p.provider.Shutdown(ctx)
}
