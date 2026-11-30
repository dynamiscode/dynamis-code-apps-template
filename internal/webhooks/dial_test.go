package webhooks

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestWebhookDialFallsBackToNextPermittedAddress(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	conn, err := dialWebhookIPs(ctx, "tcp4", port, []net.IP{net.ParseIP("::1"), net.ParseIP("127.0.0.1")}, true)
	if err != nil {
		t.Fatalf("dial second address: %v", err)
	}
	conn.Close()
}

func TestWebhookDialRejectsRestrictedAddresses(t *testing.T) {
	_, err := dialWebhookIPs(context.Background(), "tcp", "443", []net.IP{net.ParseIP("10.0.0.1"), net.ParseIP("127.0.0.1")}, false)
	if err == nil || err.Error() != "webhook endpoint resolves to a restricted address" {
		t.Fatalf("restricted addresses: %v", err)
	}
}
