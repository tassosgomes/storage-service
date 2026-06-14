package observability

import (
	"context"
	"fmt"
	"net"
	"time"
)

// FuncPinger wraps an arbitrary ping function as a Pinger.
type FuncPinger struct {
	fn func(ctx context.Context) error
}

// NewFuncPinger creates a Pinger from a plain function.
func NewFuncPinger(fn func(ctx context.Context) error) *FuncPinger {
	return &FuncPinger{fn: fn}
}

// Ping calls the underlying function.
func (p *FuncPinger) Ping(ctx context.Context) error { return p.fn(ctx) }

// ClamdPinger checks if clamd is accepting TCP connections.
type ClamdPinger struct {
	addr    string
	timeout time.Duration
}

// NewClamdPinger creates a ClamdPinger that dials clamd at addr.
func NewClamdPinger(addr string, timeout time.Duration) *ClamdPinger {
	return &ClamdPinger{addr: addr, timeout: timeout}
}

// Ping dials the clamd TCP socket to verify it is accepting connections.
func (p *ClamdPinger) Ping(_ context.Context) error {
	conn, err := net.DialTimeout("tcp", p.addr, p.timeout)
	if err != nil {
		return fmt.Errorf("clamd unreachable at %s: %w", p.addr, err)
	}
	conn.Close()
	return nil
}
