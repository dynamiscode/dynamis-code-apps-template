//go:build browser && smtpjourney

package browsertest

import (
	"os"
	"testing"
)

func TestManagedSMTPIntegratedJourney(t *testing.T) {
	fixture := newFixture(t)
	port, mailbox := os.Getenv("DCS_SMTP_PORT"), os.Getenv("DCS_SMTP_MAILBOX")
	if port == "" || mailbox == "" || os.Getenv("DCS_SMTP_HOST") == "" || os.Getenv("SSL_CERT_FILE") == "" {
		t.Fatal("DCS_SMTP_HOST, DCS_SMTP_PORT, DCS_SMTP_MAILBOX, and SSL_CERT_FILE must name a disposable local SMTP service")
	}
	fixture.managementPresetJourney(t, port, mailbox)
}
