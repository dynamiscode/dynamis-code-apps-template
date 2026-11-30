package webhooks

import (
	"context"
	"errors"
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
	conn, err := dialWebhookIPs(ctx, "tcp4", port, []net.IP{net.ParseIP("::1"), net.ParseIP("127.0.0.1")}, true, (&net.Dialer{}).DialContext)
	if err != nil {
		t.Fatalf("dial second address: %v", err)
	}
	conn.Close()
}

func TestWebhookDialRejectsRestrictedAddresses(t *testing.T) {
	_, err := dialWebhookIPs(context.Background(), "tcp", "443", []net.IP{net.ParseIP("10.0.0.1"), net.ParseIP("127.0.0.1")}, false, (&net.Dialer{}).DialContext)
	if err == nil || err.Error() != "webhook endpoint resolves to a restricted address" {
		t.Fatalf("restricted addresses: %v", err)
	}
}

func TestWebhookDialReservesTimeForFallback(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()
	attempts := 0
	dial := func(attempt context.Context, _, _ string) (net.Conn, error) {
		attempts++
		if attempts == 1 {
			firstDeadline, ok := attempt.Deadline()
			if !ok || !firstDeadline.Before(deadline) {
				t.Error("first address consumed the full request deadline")
			}
			return nil, errors.New("first address timed out")
		}
		client, server := net.Pipe()
		server.Close()
		return client, nil
	}
	conn, err := dialWebhookIPs(ctx, "tcp", "443", []net.IP{net.ParseIP("192.0.2.1"), net.ParseIP("192.0.2.2")}, false, dial)
	if err != nil || attempts != 2 {
		t.Fatalf("fallback = %v after %d attempts", err, attempts)
	}
	conn.Close()
}

func TestWebhookDialSetsBudgetWithoutParentDeadline(t *testing.T) {
	attempts := 0
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		attempts++
		deadline, ok := ctx.Deadline()
		if !ok || (attempts == 1 && time.Until(deadline) > deliveryRequestTimeout/2) {
			t.Error("first address did not receive a bounded share of the dial budget")
		}
		return nil, errors.New("unreachable")
	}
	_, err := dialWebhookIPs(context.Background(), "tcp", "443", []net.IP{net.ParseIP("192.0.2.1"), net.ParseIP("192.0.2.2")}, false, dial)
	if err == nil || attempts != 2 {
		t.Fatalf("dial error = %v after %d attempts", err, attempts)
	}
}
