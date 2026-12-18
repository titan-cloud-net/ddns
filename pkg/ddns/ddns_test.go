package ddns

import (
	"context"
	"net"
	"testing"
	"time"
)

// fakeWatcher is a minimal netlink.Watcher for tests; the real Watch mock
// lives in pkg/netlink's own test-only mocks_test.go and isn't importable here.
type fakeWatcher struct {
	updates chan net.IP
}

func (w *fakeWatcher) Watch() <-chan net.IP {
	return w.updates
}

// TestRun verifies the DDNS monitoring loop behavior
func TestRun(t *testing.T) {
	// publicIPv4/publicIPv6 are package-level state; reset them so this test
	// doesn't depend on (or leak into) other runs sharing the same binary.
	publicIPv4.Store(nil)
	publicIPv6.Store(nil)

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	// Create a mock DNS client with expected method calls
	client := NewMockClient(t)

	// Set up the initial DNS record IP address
	currentIP := net.ParseIP(`1.0.0.1`).To4()
	client.EXPECT().GetCurrentIPv4(ctx).
		Return(currentIP, `dns_record_id`, nil).
		Once()

	// Set up the new public IP address that differs from DNS
	updatedIP := net.ParseIP(`1.1.1.1`).To4()
	client.EXPECT().SetARecordIP(ctx, updatedIP, `dns_record_id`).
		Return(nil).
		Once()

	// Test Case 1: DNS record content should be updated when IP changes
	watcher := &fakeWatcher{updates: make(chan net.IP, 1)}
	watcher.updates <- updatedIP
	close(watcher.updates)
	run(ctx, client, watcher)

	// Test Case 2: DNS record update should be skipped when IP hasn't changed
	watcher = &fakeWatcher{updates: make(chan net.IP, 1)}
	watcher.updates <- net.ParseIP(`1.1.1.1`).To4()
	close(watcher.updates)
	run(ctx, client, watcher)
}

// TestRunIPv6 verifies the DDNS monitoring loop behavior for IPv6 addresses
func TestRunIPv6(t *testing.T) {
	// publicIPv4/publicIPv6 are package-level state; reset them so this test
	// doesn't depend on (or leak into) other runs sharing the same binary.
	publicIPv4.Store(nil)
	publicIPv6.Store(nil)

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	// Create a mock DNS client with expected method calls
	client := NewMockClient(t)

	// Set up the initial DNS record IP address
	currentIP := net.ParseIP(`2001:4860:4860::8888`)
	client.EXPECT().GetCurrentIPv6(ctx).
		Return(currentIP, `dns_record_id`, nil).
		Once()

	// Set up the new public IP address that differs from DNS
	updatedIP := net.ParseIP(`2606:4700:4700::1111`)
	client.EXPECT().SetAAAARecordIP(ctx, updatedIP, `dns_record_id`).
		Return(nil).
		Once()

	// Test Case 1: DNS record content should be updated when IP changes
	watcher := &fakeWatcher{updates: make(chan net.IP, 1)}
	watcher.updates <- updatedIP
	close(watcher.updates)
	run(ctx, client, watcher)

	// Test Case 2: DNS record update should be skipped when IP hasn't changed
	watcher = &fakeWatcher{updates: make(chan net.IP, 1)}
	watcher.updates <- net.ParseIP(`2606:4700:4700::1111`)
	close(watcher.updates)
	run(ctx, client, watcher)
}

// TestRunIPv6OutsideGlobalUnicast verifies that IPv6 addresses outside
// 2000::/3 never reach the DNS client, even when net.IP.IsGlobalUnicast
// accepts them
func TestRunIPv6OutsideGlobalUnicast(t *testing.T) {
	publicIPv4.Store(nil)
	publicIPv6.Store(nil)

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	// No expectations: any call to the client fails the test
	client := NewMockClient(t)

	ips := []string{
		`::192.0.2.1`,      // IPv4-compatible address on a sit (6rd) tunnel
		`64:ff9b::1.1.1.1`, // NAT64 well-known prefix
		`100::1`,           // discard-only prefix
	}
	watcher := &fakeWatcher{updates: make(chan net.IP, len(ips))}
	for _, s := range ips {
		ip := net.ParseIP(s)
		if !ip.IsGlobalUnicast() {
			t.Fatalf("%s: expected IsGlobalUnicast to accept it, or this case tests nothing", s)
		}
		watcher.updates <- ip
	}
	close(watcher.updates)
	run(ctx, client, watcher)
}
