package fiscalbase

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	standardwebhooks "github.com/standard-webhooks/standard-webhooks/libraries/go"
)

// WebhookEvent is an authenticated envelope. Data stays in its original JSON
// form so new resource fields, event types and API versions remain readable.
type WebhookEvent struct {
	ID         string          `json:"id"`
	Type       string          `json:"type"`
	APIVersion string          `json:"api_version"`
	Timestamp  time.Time       `json:"timestamp"`
	Data       json.RawMessage `json:"data"`
	Replay     json.RawMessage `json:"replay,omitempty"`
	Known      bool            `json:"-"`
	// Raw preserves the signed envelope, including fields added by future versions.
	Raw json.RawMessage `json:"-"`
}

// VerifyWebhook authenticates the unmodified HTTP body and delivery timestamp
// before parsing the envelope. Keep event.ID for deduplication. It does not
// validate every field of the event-specific resource in Data.
func VerifyWebhook(body []byte, headers http.Header, secret string) (*WebhookEvent, error) {
	timestamp := headers.Get("Webhook-Timestamp")
	if timestamp == "" || strings.Trim(timestamp, "0123456789") != "" || (len(timestamp) > 1 && timestamp[0] == '0') {
		return nil, errors.New("fiscalbase: invalid webhook timestamp")
	}
	verifier, err := standardwebhooks.NewWebhook(secret)
	if err != nil {
		return nil, err
	}
	if err = verifier.Verify(body, headers); err != nil {
		return nil, err
	}
	if !utf8.Valid(body) {
		return nil, errors.New("fiscalbase: invalid webhook UTF-8")
	}
	// JSON member names are case-sensitive; unmarshalling directly to a Go
	// struct would also accept (and let a future field overwrite) "ID"/"DATA".
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(body, &fields); err != nil {
		return nil, err
	}
	event := &WebhookEvent{Data: fields["data"], Replay: fields["replay"]}
	for name, target := range map[string]any{"id": &event.ID, "type": &event.Type, "api_version": &event.APIVersion, "timestamp": &event.Timestamp} {
		raw := fields[name]
		if len(raw) == 0 || raw[0] != '"' || json.Unmarshal(raw, target) != nil {
			return nil, errors.New("fiscalbase: invalid webhook field: " + name)
		}
	}
	if event.ID != headers.Get("Webhook-Id") || event.Data == nil {
		return nil, errors.New("fiscalbase: invalid webhook envelope")
	}
	_, known := knownEvents[event.Type]
	event.Known = known && event.APIVersion == "1"
	if event.Known && (event.Data[0] != '{' || (event.Replay != nil && string(event.Replay) != "true")) {
		return nil, errors.New("fiscalbase: invalid v1 webhook envelope")
	}
	event.Raw = bytes.Clone(body)
	return event, nil
}
