package curl

import (
	"context"
	"net"
	"time"
)

type Request struct {
	Method                *string
	URL                   *string
	Token                 *string
	BasicAuth             *BasicAuth
	RequestID             *string
	ResponseHeaderTimeout *time.Duration
	IdleConnTimeout       *time.Duration
	DialContext           func(ctx context.Context, network string, addr string) (net.Conn, error)
	DisableCompression    bool
	InsecureSkipVerify    bool
	Referer               *string
	ContentType           *string
	Cookie                *string
	Body                  []byte
}

type BasicAuth struct {
	User     string
	Password string
}
