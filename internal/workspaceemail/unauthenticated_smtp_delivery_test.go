package workspaceemail

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/textproto"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
)

func TestUnauthenticatedSMTPDelivery(t *testing.T) {
	if address := os.Getenv("DCS303_TEST_SMTP_ADDRESS"); address != "" {
		ca, err := os.ReadFile(os.Getenv("DCS303_TEST_SMTP_CA"))
		if err != nil {
			t.Fatal(err)
		}
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(ca) {
			t.Fatal("invalid SMTP test CA")
		}
		x509.SetFallbackRoots(roots)
		host, portText, err := net.SplitHostPort(address)
		if err != nil {
			t.Fatal(err)
		}
		port, err := strconv.Atoi(portText)
		if err != nil {
			t.Fatal(err)
		}
		service, db, actor, _ := testService(t, nil)
		service.login = func(ctx context.Context, cfg config.Mail, name string) error {
			sender, err := appmail.NewWorkspaceSMTP(cfg, name)
			if err != nil {
				return err
			}
			return sender.TestLogin(ctx)
		}
		input := SaveInput{Provider: ProviderSMTP, SenderAddress: "sender@example.com", Host: host, Port: port}
		if err := service.Save(context.Background(), actor, actor.WorkspaceID, input, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		var target identity.WorkspaceID
		now := time.Now().UTC().Format(time.RFC3339Nano)
		if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Child", now).Scan(&target); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, target, actor.WorkspaceID, now, `{"connections":{"exercise":true,"delegate":true}}`); err != nil {
			t.Fatal(err)
		}
		view, err := service.Managed(context.Background(), actor, target)
		if err != nil {
			t.Fatal(err)
		}
		if err := service.ApplyManaged(context.Background(), actor, target, view.ReviewToken, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		if err := service.SendFor(context.Background(), target.String(), "recipient@example.com", "SMTP delivery test", "message body"); err != nil {
			t.Fatal(err)
		}
		return
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "localhost"}, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	tlsCert, err := tls.X509KeyPair(certPEM, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}))
	if err != nil {
		t.Fatal(err)
	}
	caFile := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(caFile, certPEM, 0600); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	messages := make(chan string, 1)
	errs := make(chan error, 3)
	go func() {
		for range 3 {
			conn, err := listener.Accept()
			if err != nil {
				errs <- err
				return
			}
			go func() {
				if err := serveUnauthenticatedSMTP(conn, tlsCert, messages); err != nil {
					errs <- err
				}
			}()
		}
	}()
	childCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(childCtx, os.Args[0], "-test.run=^TestUnauthenticatedSMTPDelivery$", "-test.count=1")
	cmd.Env = append(os.Environ(), "DCS303_TEST_SMTP_ADDRESS="+listener.Addr().String(), "DCS303_TEST_SMTP_CA="+caFile, "GODEBUG=x509usefallbackroots=1")
	if output, err := cmd.CombinedOutput(); err != nil {
		select {
		case serverErr := <-errs:
			t.Fatalf("SMTP client: %v: %s; server: %v", err, output, serverErr)
		default:
			t.Fatalf("SMTP client: %v: %s", err, output)
		}
	}
	select {
	case message := <-messages:
		if !strings.Contains(message, "Subject: SMTP delivery test") || !strings.Contains(message, "message body") {
			t.Fatal("SMTP server received an incomplete message")
		}
	case err := <-errs:
		t.Fatal(err)
	case <-time.After(5 * time.Second):
		t.Fatal("SMTP server did not receive a message")
	}
}

func serveUnauthenticatedSMTP(conn net.Conn, certificate tls.Certificate, messages chan<- string) error {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := fmt.Fprint(conn, "220 localhost SMTP\r\n"); err != nil {
		return err
	}
	reader := bufio.NewReader(conn)
	line, err := reader.ReadString('\n')
	if err != nil || !strings.HasPrefix(line, "EHLO ") {
		return fmt.Errorf("expected EHLO: %q %v", line, err)
	}
	if _, err := fmt.Fprint(conn, "250-localhost\r\n250 STARTTLS\r\n"); err != nil {
		return err
	}
	line, err = reader.ReadString('\n')
	if err != nil || strings.TrimSpace(line) != "STARTTLS" {
		return fmt.Errorf("expected STARTTLS: %q %v", line, err)
	}
	if _, err := fmt.Fprint(conn, "220 begin TLS\r\n"); err != nil {
		return err
	}
	secured := tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12})
	if err := secured.Handshake(); err != nil {
		return err
	}
	reader = bufio.NewReader(secured)
	for {
		line, err = reader.ReadString('\n')
		if err != nil {
			return err
		}
		switch {
		case strings.HasPrefix(line, "EHLO "), strings.TrimSpace(line) == "MAIL FROM:<sender@example.com>", strings.TrimSpace(line) == "RCPT TO:<recipient@example.com>":
			_, err = fmt.Fprint(secured, "250 OK\r\n")
		case strings.TrimSpace(line) == "DATA":
			if _, err = fmt.Fprint(secured, "354 send data\r\n"); err != nil {
				return err
			}
			var body []byte
			body, err = textproto.NewReader(reader).ReadDotBytes()
			if err == nil {
				messages <- string(body)
				_, err = fmt.Fprint(secured, "250 queued\r\n")
			}
		case strings.TrimSpace(line) == "QUIT":
			_, err = fmt.Fprint(secured, "221 bye\r\n")
			return err
		default:
			return fmt.Errorf("unexpected SMTP command: %q", strings.TrimSpace(line))
		}
		if err != nil {
			return err
		}
	}
}
