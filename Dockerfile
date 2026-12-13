FROM golang:alpine AS builder

WORKDIR /app

ARG BINARY_NAME=sci-analysis
ARG VERSION_NAME=v0.0.0-dev

ADD go.mod .

COPY ./ ./

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -a -mod=vendor -trimpath -ldflags="-s -w -X 'sci-analysis/internal/config.version=${VERSION_NAME}'" -o ./${BINARY_NAME} ./cmd/main.go

FROM alpine

ARG BINARY_NAME=sci-analysis
ARG CONFIG=.config.json

ENV LANG=C.UTF-8
ENV LC_ALL=C.UTF-8

WORKDIR /app

COPY --from=builder /app/configs/${CONFIG} /app/configs/.config.json
COPY --from=builder /app/${BINARY_NAME} /app/app

CMD [ "./app" ]