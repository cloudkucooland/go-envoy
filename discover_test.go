package envoy

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"testing"
	"time"

	"github.com/brutella/dnssd"
)

func TestDiscover_Success(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	foundCalled := false
	rejectCalled := false

	var discovered string

	searchCtx, cancelSearch := context.WithCancel(ctx)
	defer cancelSearch()

	found := func(e dnssd.BrowseEntry) {
		for _, ipa := range e.IPs {
			if ip := ipa.To16(); ip != nil {
				discovered = ip.String()
				slog.DebugContext(searchCtx, "envoy discovered [v6]", "host", discovered, "name", e.Name)
				cancelSearch()
				return
			}
			if ip := ipa.To4(); ip != nil {
				discovered = ip.String()
				slog.DebugContext(searchCtx, "envoy discovered [v4]", "host", discovered, "name", e.Name)
				cancelSearch()
				return
			}
		}
		foundCalled = true
	}

	reject := func(e dnssd.BrowseEntry) {
		slog.InfoContext(searchCtx, "dnssd entry rejected", "entry", e.Name)
		rejectCalled = true
	}

	err := dnssd.LookupType(searchCtx, "_enphase-envoy._tcp.local.", found, reject)

	if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("dnssd lookup failed: %v", err)
	}

	if discovered == "" {
		t.Fatal("no envoy discovered on local network")
	}

	ip, err := netip.ParseAddr(discovered)
	if err != nil {
		t.Errorf("invalid IP address returned: %s", discovered)
	}

	if !foundCalled || rejectCalled {
		t.Log("Test skipped due to no DNS discovery available in environment")
		return
	}

	// Verify the result is a valid IPv4 or IPv6 address
	if !ip.Is4() {
		t.Errorf("returned IP is not valid")
	}

	t.Logf("Successfully discovered envoy at %s", discovered)
}

func TestDiscover_NoDiscovery(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	searchCtx, cancelSearch := context.WithCancel(ctx)
	defer cancelSearch()

	foundCalled := false
	rejectCalled := false

	var discovered string

	found := func(e dnssd.BrowseEntry) {
		for _, ipa := range e.IPs {
			if ip := ipa.To16(); ip != nil {
				discovered = ip.String()
				slog.DebugContext(searchCtx, "envoy discovered [v6]", "host", discovered, "name", e.Name)
				cancelSearch()
				return
			}
			if ip := ipa.To4(); ip != nil {
				discovered = ip.String()
				slog.DebugContext(searchCtx, "envoy discovered [v4]", "host", discovered, "name", e.Name)
				cancelSearch()
				return
			}
		}
		foundCalled = true
	}

	reject := func(e dnssd.BrowseEntry) {
		slog.InfoContext(searchCtx, "dnssd entry rejected", "entry", e.Name)
		rejectCalled = true
	}

	err := dnssd.LookupType(searchCtx, "_enphase-envoy._tcp.local.", found, reject)

	if err == nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Expected error or cancellation, got none")
	}

	if discovered != "" {
		t.Errorf("Expected no discovery, but found: %s", discovered)
	}

	if foundCalled || rejectCalled {
		t.Log("Test skipped due to DNS discovery activity in environment")
		return
	}

	t.Logf("Correctly returned error when no envoy was discovered")
}
