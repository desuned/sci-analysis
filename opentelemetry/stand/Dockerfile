FROM golang:1.24-alpine AS builder
ARG SERVICE
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -mod=vendor -ldflags="-s -w" -o /out/app ./cmd/${SERVICE}

FROM alpine:3.21
COPY --from=builder /out/app /usr/local/bin/app
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/app"]
