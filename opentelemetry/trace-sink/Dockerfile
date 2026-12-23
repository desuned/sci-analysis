FROM golang:1.24-alpine AS builder
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -mod=vendor -ldflags="-s -w" -o /out/trace-sink .

FROM alpine:3.21
COPY --from=builder /out/trace-sink /usr/local/bin/trace-sink
EXPOSE 4317 8081
ENTRYPOINT ["/usr/local/bin/trace-sink"]
