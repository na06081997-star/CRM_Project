package config

import (
	"fmt"
	"testing"
)

func TestMetricsWhitelistAcceptsAddressesAndRanges(t *testing.T) {
	got, err := parsePrefixes("203.0.113.7, 10.0.0.0/8,2001:db8::/32")
	if err != nil || fmt.Sprint(got) != "[203.0.113.7/32 10.0.0.0/8 2001:db8::/32]" {
		t.Fatalf("got %v %v", got, err)
	}
	if got, err := parsePrefixes(""); err != nil || len(got) != 0 {
		t.Fatalf("empty: %v %v", got, err)
	}
	if _, err := parsePrefixes("prometheus.example.org"); err == nil {
		t.Fatal("a host name must be rejected, not silently ignored")
	}
}
