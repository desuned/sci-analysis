package slog

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"time"
	"uuid"

	pkgcurl "sci-analysis/pkg/curl"
)

type CreateLogRequest struct {
	Timestamp    int64  `json:"timestamp"`
	NodeHostName string `json:"node_host_name"`
	ServiceName  string `json:"service_name"`
	Level        string `json:"level"`
	Message      string `json:"message"`
}

type HTTPWriter struct {
	URL         string
	ServiceName string
	LogLevel    string
}

func NewHTTPWriter(url, serviceName, logLevel string) *HTTPWriter {
	return &HTTPWriter{
		URL:         url,
		ServiceName: serviceName,
		LogLevel:    logLevel,
	}
}

func (w *HTTPWriter) Write(log []byte) (n int, err error) {
	timeout := 30 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	logRequest, err := json.Marshal(getLogRequest(string(log), w.ServiceName, w.LogLevel))
	if err != nil {
		return 0, err
	}

	resp, err := pkgcurl.SendRequest(ctx, &pkgcurl.Request{
		Method:                new(http.MethodPost),
		URL:                   &w.URL,
		RequestID:             new(uuid.NewV7().String()),
		ResponseHeaderTimeout: &timeout,
		InsecureSkipVerify:    true,
		ContentType:           new("application/json"),
		Body:                  logRequest,
	})
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	return len(log), nil
}

func getLogRequest(log, serviceName, logLevel string) CreateLogRequest {
	hostname, errHostname := os.Hostname()
	if errHostname != nil {
		hostname = ""
	}

	return CreateLogRequest{
		Timestamp:    time.Now().Unix(),
		NodeHostName: hostname,
		ServiceName:  serviceName,
		Level:        logLevel,
		Message:      log,
	}
}
