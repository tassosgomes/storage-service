// Package scanner provides the Scanner interface and a ClamAV clamd implementation.
package scanner

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

const (
	chunkSize  = 4096
	maxRespLen = 1024
)

// ScanResult holds the outcome of a malware scan.
type ScanResult struct {
	IsClean   bool
	VirusName string
}

// Scanner can scan a byte stream for malware.
type Scanner interface {
	Scan(ctx context.Context, r io.Reader) (ScanResult, error)
}

// ClamdScanner connects to a clamd daemon via TCP and scans using the INSTREAM protocol.
type ClamdScanner struct {
	addr    string
	timeout time.Duration
}

// NewClamdScanner creates a ClamdScanner connecting to addr (e.g. "127.0.0.1:3310").
func NewClamdScanner(addr string, timeout time.Duration) *ClamdScanner {
	return &ClamdScanner{addr: addr, timeout: timeout}
}

// Scan streams content to clamd via TCP INSTREAM and returns the scan verdict.
func (s *ClamdScanner) Scan(ctx context.Context, r io.Reader) (ScanResult, error) {
	conn, err := net.DialTimeout("tcp", s.addr, s.timeout)
	if err != nil {
		return ScanResult{}, fmt.Errorf("connect to clamd at %s: %w", s.addr, err)
	}
	defer conn.Close()

	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			return ScanResult{}, fmt.Errorf("set deadline: %w", err)
		}
	}

	if _, err := conn.Write([]byte("zINSTREAM\x00")); err != nil {
		return ScanResult{}, fmt.Errorf("send INSTREAM command: %w", err)
	}

	buf := make([]byte, chunkSize)
	for {
		n, readErr := r.Read(buf)
		if n > 0 {
			lenBuf := make([]byte, 4)
			binary.BigEndian.PutUint32(lenBuf, uint32(n))
			if _, err := conn.Write(lenBuf); err != nil {
				return ScanResult{}, fmt.Errorf("send chunk length: %w", err)
			}
			if _, err := conn.Write(buf[:n]); err != nil {
				return ScanResult{}, fmt.Errorf("send chunk data: %w", err)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return ScanResult{}, fmt.Errorf("read content for scan: %w", readErr)
		}
	}

	// Zero-length chunk signals end of stream.
	if _, err := conn.Write([]byte{0, 0, 0, 0}); err != nil {
		return ScanResult{}, fmt.Errorf("send end of stream: %w", err)
	}

	respBuf := make([]byte, maxRespLen)
	n, err := conn.Read(respBuf)
	if err != nil {
		return ScanResult{}, fmt.Errorf("read clamd response: %w", err)
	}

	return parseClamdResponse(strings.Trim(string(respBuf[:n]), "\x00\r\n\t "))
}

// parseClamdResponse interprets a clamd scan result line.
// Expected formats: "stream: OK" or "stream: <VirusName> FOUND".
func parseClamdResponse(resp string) (ScanResult, error) {
	if strings.HasSuffix(resp, " OK") {
		return ScanResult{IsClean: true}, nil
	}
	if strings.HasSuffix(resp, " FOUND") {
		// "stream: Eicar-Test-Signature FOUND"
		parts := strings.Fields(resp)
		if len(parts) >= 3 {
			virusName := strings.Join(parts[1:len(parts)-1], " ")
			return ScanResult{IsClean: false, VirusName: virusName}, nil
		}
		return ScanResult{IsClean: false}, nil
	}
	return ScanResult{}, fmt.Errorf("unexpected clamd response: %q", resp)
}
