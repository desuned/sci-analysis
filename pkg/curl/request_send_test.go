package curl

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func strPtr(s string) *string {
	return &s
}

func newReq(url string) *Request {
	m, u, ct := http.MethodGet, url, AppJSON
	return &Request{Method: &m, URL: &u, ContentType: &ct}
}

func TestValidateRequest(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		req     *Request
		wantErr string
	}{
		{
			name:    "nil request",
			req:     nil,
			wantErr: "не заданы параметры запроса",
		},
		{
			name: "method not set",
			req: &Request{
				URL:         strPtr("http://localhost"),
				ContentType: strPtr(AppJSON),
			},
			wantErr: "не задан метод запроса",
		},
		{
			name: "url not set",
			req: &Request{
				Method:      strPtr(http.MethodGet),
				ContentType: strPtr(AppJSON),
			},
			wantErr: "не задан адрес запроса",
		},
		{
			name: "content type not set",
			req: &Request{
				Method: strPtr(http.MethodGet),
				URL:    strPtr("http://localhost"),
			},
			wantErr: "не задан тип содержимого запроса",
		},
		{
			name: "valid request",
			req: &Request{
				Method:      strPtr(http.MethodGet),
				URL:         strPtr("http://localhost"),
				ContentType: strPtr(AppJSON),
			},
			wantErr: "",
		},
	}

	for i := range tests {
		tt := tests[i]
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := validateRequest(tt.req)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("validateRequest() unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("validateRequest() want error containing %q, got nil", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("validateRequest() error = %q, want containing %q", err.Error(), tt.wantErr)
			}
		})
	}
}

func TestSetDefaultParams(t *testing.T) {
	t.Parallel()

	t.Run("defaults applied when nil", func(t *testing.T) {
		t.Parallel()

		r := &Request{}
		setDefaultParams(r)

		if r.ResponseHeaderTimeout == nil {
			t.Fatal("ResponseHeaderTimeout not set")
		}
		if *r.ResponseHeaderTimeout != 30*time.Second {
			t.Fatalf("ResponseHeaderTimeout = %v, want 30s", *r.ResponseHeaderTimeout)
		}

		if r.IdleConnTimeout == nil {
			t.Fatal("IdleConnTimeout not set")
		}
		if *r.IdleConnTimeout != 90*time.Second {
			t.Fatalf("IdleConnTimeout = %v, want 90s", *r.IdleConnTimeout)
		}

		if r.DialContext == nil {
			t.Fatal("DialContext not set")
		}
	})

	t.Run("existing values preserved", func(t *testing.T) {
		t.Parallel()

		hdrTimeout := 5 * time.Second
		idleTimeout := 7 * time.Second
		dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
			return nil, errors.New("dial not implemented")
		}
		r := &Request{
			ResponseHeaderTimeout: &hdrTimeout,
			IdleConnTimeout:       &idleTimeout,
			DialContext:           dial,
		}
		setDefaultParams(r)

		if *r.ResponseHeaderTimeout != hdrTimeout {
			t.Fatalf("ResponseHeaderTimeout = %v, want %v", *r.ResponseHeaderTimeout, hdrTimeout)
		}
		if *r.IdleConnTimeout != idleTimeout {
			t.Fatalf("IdleConnTimeout = %v, want %v", *r.IdleConnTimeout, idleTimeout)
		}
		if r.DialContext == nil {
			t.Fatal("DialContext lost")
		}
	})
}

type recordedRequest struct {
	method string
	path   string
	header http.Header
	body   []byte
}

func TestSendRequestSendsAllFieldsAndHeaders(t *testing.T) {
	t.Parallel()

	got := make(chan *recordedRequest, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		got <- &recordedRequest{
			method: r.Method,
			path:   r.URL.Path,
			header: r.Header.Clone(),
			body:   body,
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()

	method := http.MethodPost
	url := server.URL + "/submit"
	token := "Bearer secret-token"
	requestID := "req-001"
	referer := "https://source.example.com/page"
	contentType := AppJSON
	cookie := "session=abc123"
	payload := []byte(`{"key":"value"}`)

	resp, err := SendRequest(context.Background(), &Request{
		Method:      &method,
		URL:         &url,
		Token:       &token,
		RequestID:   &requestID,
		Referer:     &referer,
		ContentType: &contentType,
		Cookie:      &cookie,
		Body:        payload,
	})
	if err != nil {
		t.Fatalf("SendRequest() unexpected error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("resp.StatusCode = %d, want %d", resp.StatusCode, http.StatusCreated)
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	if string(respBody) != "ok" {
		t.Fatalf("response body = %q, want %q", string(respBody), "ok")
	}

	rec := <-got
	if rec.method != method {
		t.Errorf("method = %q, want %q", rec.method, method)
	}
	if rec.path != "/submit" {
		t.Errorf("path = %q, want /submit", rec.path)
	}
	if rec.header.Get(ContentType) != contentType {
		t.Errorf("Content-Type = %q, want %q", rec.header.Get(ContentType), contentType)
	}
	if rec.header.Get(AuthorizationHeader) != token {
		t.Errorf("Authorization = %q, want %q", rec.header.Get(AuthorizationHeader), token)
	}
	if rec.header.Get(XRequestID) != requestID {
		t.Errorf("X-Request-UUID = %q, want %q", rec.header.Get(XRequestID), requestID)
	}
	if rec.header.Get(REFERER) != referer {
		t.Errorf("Referer = %q, want %q", rec.header.Get(REFERER), referer)
	}
	if rec.header.Get(Cookie) != cookie {
		t.Errorf("Cookie = %q, want %q", rec.header.Get(Cookie), cookie)
	}
	if !bytes.Equal(rec.body, payload) {
		t.Errorf("body = %q, want %q", string(rec.body), string(payload))
	}
}

func TestSendRequestOmitsOptionalHeaders(t *testing.T) {
	t.Parallel()

	got := make(chan http.Header, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got <- r.Header.Clone()
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	resp, err := SendRequest(context.Background(), newReq(server.URL))
	if err != nil {
		t.Fatalf("SendRequest() unexpected error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("resp.StatusCode = %d, want 200", resp.StatusCode)
	}

	header := <-got
	if header.Get(AuthorizationHeader) != "" {
		t.Errorf("Authorization = %q, want empty", header.Get(AuthorizationHeader))
	}
	if header.Get(XRequestID) != "" {
		t.Errorf("X-Request-UUID = %q, want empty", header.Get(XRequestID))
	}
	if header.Get(REFERER) != "" {
		t.Errorf("Referer = %q, want empty", header.Get(REFERER))
	}
	if header.Get(Cookie) != "" {
		t.Errorf("Cookie = %q, want empty", header.Get(Cookie))
	}
}

func TestSendRequestValidationError(t *testing.T) {
	t.Parallel()

	resp, err := SendRequest(context.Background(), nil)
	if err == nil {
		t.Fatal("SendRequest(nil) want error, got nil")
	}
	if resp != nil {
		t.Fatalf("SendRequest(nil) resp = %v, want nil", resp)
	}
	if !strings.Contains(err.Error(), "не заданы параметры запроса") {
		t.Fatalf("error = %q, want containing %q", err.Error(), "не заданы параметры запроса")
	}
}

func TestSendRequestNon2xxStatus(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("boom"))
	}))
	defer server.Close()

	resp, err := SendRequest(context.Background(), newReq(server.URL))
	if err != nil {
		t.Fatalf("SendRequest() unexpected error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("resp.StatusCode = %d, want 500", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	if string(body) != "boom" {
		t.Fatalf("response body = %q, want %q", string(body), "boom")
	}
}

func TestSendRequestCanceledContext(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	resp, err := SendRequest(ctx, newReq(server.URL))
	if resp != nil {
		resp.Body.Close()
	}
	if err == nil {
		t.Fatal("SendRequest() want error for canceled context, got nil")
	}
}

func TestSendRequestCustomDialContext(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	req := newReq(server.URL)
	req.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		return nil, errors.New("dial refused")
	}

	resp, err := SendRequest(context.Background(), req)
	if resp != nil {
		resp.Body.Close()
	}
	if err == nil {
		t.Fatal("SendRequest() want error from custom DialContext, got nil")
	}
}

func TestSendRequestDisableCompression(t *testing.T) {
	t.Parallel()

	t.Run("compression enabled by default", func(t *testing.T) {
		t.Parallel()

		got := make(chan string, 1)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got <- r.Header.Get("Accept-Encoding")
			w.WriteHeader(http.StatusOK)
		}))
		defer server.Close()

		resp, err := SendRequest(context.Background(), newReq(server.URL))
		if err != nil {
			t.Fatalf("SendRequest() unexpected error: %v", err)
		}
		defer resp.Body.Close()

		if ae := <-got; ae == "" {
			t.Error("want Accept-Encoding header, got empty")
		}
	})

	t.Run("compression disabled omits header", func(t *testing.T) {
		t.Parallel()

		got := make(chan string, 1)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got <- r.Header.Get("Accept-Encoding")
			w.WriteHeader(http.StatusOK)
		}))
		defer server.Close()

		req := newReq(server.URL)
		req.DisableCompression = true

		resp, err := SendRequest(context.Background(), req)
		if err != nil {
			t.Fatalf("SendRequest() unexpected error: %v", err)
		}
		defer resp.Body.Close()

		if ae := <-got; ae != "" {
			t.Errorf("want no Accept-Encoding, got %q", ae)
		}
	})
}
