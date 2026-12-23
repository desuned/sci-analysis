# SCI OTLP Test Stand

Лёгкий Docker Compose стенд для генерации и сбора OTLP-трасс в человекочитаемом формате, соответствующем gRPC-контракту `opentelemetry.proto.collector.trace.v1.TraceService/Export` (`ExportTraceServiceRequest`).

## Состав стенда

- **Микросервисы (`stand/`):**
  - `gateway` (depth=1): точка входа, сценарии чекаута, самовызова и шума
  - `orders`: вызывает `pricing`, `billing`, `notifier` (смешанное ребро sync/async), имитирует `503` для сценария ретрая
  - `pricing` (hub, `DELAY_MS=5`): вызывается из `gateway`, `orders` и `billing`
  - `billing` (bottleneck, `DELAY_MS=120`): вызывает `pricing` и участвует в контролируемом цикле `orders → billing → orders`
  - `notifier`: принимает синхронные вызовы (`/notify-sync`) и асинхронные сообщения (`/notify-async` — новый root-спан `SPAN_KIND_CONSUMER` со `span link` на `SPAN_KIND_PRODUCER`)
  - `loadgen`: генератор сценариев по `loadgen/scenarios.yaml`
- **Слой сбора:**
  - `otel-collector` (`otel/opentelemetry-collector-contrib:0.123.0`): принимает OTLP gRPC (`:4317`) и HTTP (`:4318`) и пересылает батчи по gRPC в `trace-sink`
  - `trace-sink`: Go gRPC-сервер, сохраняющий каждый `ExportTraceServiceRequest` в:
    - `output/traces.otlp.jsonl` — формат OTLP/JSON (hex ID + строковые enum `SPAN_KIND_*`)
    - `output/traces.protojson.jsonl` — строгий `protojson` (base64 ID, декодируется через `protojson.Unmarshal`)

## Быстрый старт

```bash
# Очистить старые файлы и прогнать все сценарии из loadgen/scenarios.yaml
make run

# Сводка по собранным трассам
make stats

# Сравнить traceId в otlp_json (hex) и protojson (base64)
head -n 1 output/traces.otlp.jsonl | jq '.resourceSpans[0].scopeSpans[0].spans[0].traceId'
head -n 1 output/traces.protojson.jsonl | jq '.resourceSpans[0].scopeSpans[0].spans[0].traceId'

# Переопределить сценарии на лету
make run SCENARIOS="checkout:10,checkout_retry:3" ROUNDS=2
```

## Подключение OpenTelemetry Demo / Google Online Boutique

Достаточно поднять только слой сбора (`docker compose up -d trace-sink otel-collector`) и указать внешнему стенду `OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4317`.
