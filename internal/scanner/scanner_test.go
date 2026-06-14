package scanner

import (
	"strings"
	"testing"
)

func TestParseClamdResponse_OK(t *testing.T) {
	res, err := parseClamdResponse("stream: OK")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.IsClean {
		t.Error("expected IsClean=true for OK response")
	}
	if res.VirusName != "" {
		t.Errorf("VirusName = %q, want empty", res.VirusName)
	}
}

func TestParseClamdResponse_Found(t *testing.T) {
	res, err := parseClamdResponse("stream: Eicar-Test-Signature FOUND")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.IsClean {
		t.Error("expected IsClean=false for FOUND response")
	}
	if res.VirusName != "Eicar-Test-Signature" {
		t.Errorf("VirusName = %q, want Eicar-Test-Signature", res.VirusName)
	}
}

func TestParseClamdResponse_MultiWordVirus(t *testing.T) {
	res, err := parseClamdResponse("stream: Win.Trojan.Generic-12345 FOUND")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.IsClean {
		t.Error("expected IsClean=false")
	}
	if res.VirusName != "Win.Trojan.Generic-12345" {
		t.Errorf("VirusName = %q", res.VirusName)
	}
}

func TestParseClamdResponse_Unexpected(t *testing.T) {
	_, err := parseClamdResponse("some garbage response")
	if err == nil {
		t.Fatal("expected error for unexpected response")
	}
	if !strings.Contains(err.Error(), "unexpected clamd response") {
		t.Errorf("error = %q, want to contain 'unexpected clamd response'", err.Error())
	}
}

func TestParseClamdResponse_Empty(t *testing.T) {
	_, err := parseClamdResponse("")
	if err == nil {
		t.Fatal("expected error for empty response")
	}
}
