package mail

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"
)

// PostmarkBaseURL is the production Postmark API origin.
const PostmarkBaseURL = "https://api.postmarkapp.com"

// Postmark sends mail through Postmark's HTTPS API with a server token.
type Postmark struct {
	baseURL string
	token   string
	from    string
	name    string
}

// postmarkClient bounds every Postmark call. It never follows redirects, so the
// server and account tokens cannot be forwarded to another origin.
var postmarkClient = &http.Client{
	Timeout:       10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// PostmarkDomain is one sending domain on the Postmark account.
type PostmarkDomain struct {
	Name                     string `json:"Name"`
	DKIMVerified             bool   `json:"DKIMVerified"`
	ReturnPathDomainVerified bool   `json:"ReturnPathDomainVerified"`
}

// NewPostmark builds a sender. senderName becomes the display name in From.
func NewPostmark(baseURL, serverToken, from, senderName string) (*Postmark, error) {
	if _, err := mail.ParseAddress(from); err != nil {
		return nil, errors.New("sender address must be a valid address")
	}
	if serverToken == "" {
		return nil, errors.New("Postmark server token is required")
	}
	return &Postmark{baseURL: baseURL, token: serverToken, from: from, name: senderName}, nil
}

func (p *Postmark) fromHeader() string {
	if p.name == "" {
		return p.from
	}
	return (&mail.Address{Name: p.name, Address: p.from}).String()
}

// Send posts one message. Response bodies are never echoed into errors.
func (p *Postmark) Send(ctx context.Context, recipient, subject, body string) error {
	return p.send(ctx, recipient, subject, body, "")
}

// SendTracked attaches an opaque reference to the submitted message.
func (p *Postmark) SendTracked(ctx context.Context, recipient, subject, body, reference string) error {
	if !validSubmissionReference(reference) {
		return errors.New("invalid Postmark submission reference")
	}
	return p.send(ctx, recipient, subject, body, reference)
}

func validSubmissionReference(reference string) bool {
	if len(reference) != 64 || strings.ToLower(reference) != reference {
		return false
	}
	_, err := hex.DecodeString(reference)
	return err == nil
}

func (p *Postmark) send(ctx context.Context, recipient, subject, body, reference string) error {
	if strings.ContainsAny(recipient+subject, "\r\n") {
		return errors.New("mail header contains invalid characters")
	}
	message := map[string]any{
		"From": p.fromHeader(), "To": recipient, "Subject": subject, "TextBody": body,
	}
	if reference != "" {
		message["Metadata"] = map[string]string{"invite_ref": reference}
	}
	payload, err := json.Marshal(message)
	if err != nil {
		return errors.New("Postmark message encoding failed")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/email", bytes.NewReader(payload))
	if err != nil {
		return errors.New("Postmark request failed")
	}
	request.Header.Set("X-Postmark-Server-Token", p.token)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")
	response, err := postmarkClient.Do(request)
	if err != nil {
		return errors.New("Postmark request failed")
	}
	defer response.Body.Close()
	var result struct {
		ErrorCode int `json:"ErrorCode"`
	}
	// Postmark can report a rejected message with a 2xx status, so the envelope is checked too.
	decodeErr := json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&result)
	if response.StatusCode < 200 || response.StatusCode > 299 || decodeErr != nil || result.ErrorCode != 0 {
		return errors.New("Postmark rejected the message")
	}
	return nil
}

// SubmissionAccepted confirms only that Postmark has a matching submission.
func (p *Postmark) SubmissionAccepted(ctx context.Context, recipient, reference string) (bool, error) {
	if !validSubmissionReference(reference) || recipient == "" {
		return false, errors.New("invalid Postmark submission lookup")
	}
	query := url.Values{"count": {"1"}, "offset": {"0"}, "metadata_invite_ref": {reference}, "recipient": {recipient}}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, p.baseURL+"/messages/outbound?"+query.Encode(), nil)
	if err != nil {
		return false, errors.New("Postmark lookup failed")
	}
	request.Header.Set("X-Postmark-Server-Token", p.token)
	request.Header.Set("Accept", "application/json")
	response, err := postmarkClient.Do(request)
	if err != nil {
		return false, errors.New("Postmark lookup failed")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return false, errors.New("Postmark lookup failed")
	}
	var result struct {
		TotalCount *int `json:"TotalCount"`
		Messages   []struct {
			Recipients []string          `json:"Recipients"`
			Metadata   map[string]string `json:"Metadata"`
		} `json:"Messages"`
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, (64<<10)+1))
	if err != nil || len(data) > 64<<10 || json.Unmarshal(data, &result) != nil || result.TotalCount == nil || result.Messages == nil {
		return false, errors.New("Postmark lookup returned an invalid response")
	}
	if *result.TotalCount != 1 || len(result.Messages) != 1 || result.Messages[0].Metadata["invite_ref"] != reference {
		return false, nil
	}
	for _, address := range result.Messages[0].Recipients {
		if address == recipient {
			return true, nil
		}
	}
	return false, nil
}

// PostmarkServerCheck reads the server the token belongs to. It sends nothing.
func PostmarkServerCheck(ctx context.Context, baseURL, serverToken string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/server", nil)
	if err != nil {
		return errors.New("Postmark request failed")
	}
	request.Header.Set("X-Postmark-Server-Token", serverToken)
	request.Header.Set("Accept", "application/json")
	response, err := postmarkClient.Do(request)
	if err != nil {
		return errors.New("Postmark request failed")
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		return errors.New("Postmark rejected the server token")
	}
	if response.StatusCode != http.StatusOK {
		return errors.New("Postmark check failed")
	}
	return nil
}

// PostmarkDomains lists the account's sending domains. It sends nothing.
func PostmarkDomains(ctx context.Context, baseURL, accountToken string) ([]PostmarkDomain, error) {
	var all []PostmarkDomain
	for page := 0; page < postmarkDomainPageCap; page++ {
		domains, total, err := postmarkDomainPage(ctx, baseURL, accountToken, page*postmarkDomainPageSize)
		if err != nil {
			return nil, err
		}
		all = append(all, domains...)
		if len(all) >= total || len(domains) == 0 {
			return all, nil
		}
	}
	// A sender domain past the cap would read as not_found, so fail the check instead.
	return nil, errors.New("Postmark account has too many sending domains to check")
}

// postmarkDomainPageSize is the page size requested from /domains. Postmark caps pages at 500; 100 keeps responses small.
const postmarkDomainPageSize = 100

// postmarkDomainPageCap bounds the paging loop: 1000 domains. Accounts beyond it fail the check clearly.
const postmarkDomainPageCap = 10

// postmarkDomainPage reads one page of /domains and returns it with the account's total domain count.
func postmarkDomainPage(ctx context.Context, baseURL, accountToken string, offset int) ([]PostmarkDomain, int, error) {
	url := fmt.Sprintf("%s/domains?count=%d&offset=%d", baseURL, postmarkDomainPageSize, offset)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, errors.New("Postmark request failed")
	}
	request.Header.Set("X-Postmark-Account-Token", accountToken)
	request.Header.Set("Accept", "application/json")
	response, err := postmarkClient.Do(request)
	if err != nil {
		return nil, 0, errors.New("Postmark request failed")
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		return nil, 0, errors.New("Postmark rejected the account token")
	}
	if response.StatusCode != http.StatusOK {
		return nil, 0, errors.New("Postmark check failed")
	}
	var page struct {
		TotalCount int              `json:"TotalCount"`
		Domains    []PostmarkDomain `json:"Domains"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 256<<10)).Decode(&page); err != nil {
		return nil, 0, errors.New("Postmark response was unreadable")
	}
	return page.Domains, page.TotalCount, nil
}
