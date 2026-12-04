package fiscalbase

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

const webhookKey = "local-test-key"

func TestPublicWebhookVector(t *testing.T) {
	data, err := os.ReadFile("testdata/signed-delivery.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		DeliveredAt         time.Time
		TestSecret, RawBody string
		Headers             map[string]string
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	headers := make(http.Header)
	for name, value := range fixture.Headers {
		headers.Set(name, value)
	}
	synctest.Test(t, func(t *testing.T) {
		time.Sleep(time.Until(fixture.DeliveredAt))
		event, err := VerifyWebhook([]byte(fixture.RawBody), headers, fixture.TestSecret)
		if err != nil || !event.Known || event.Type != "stock_level.ran_out" {
			t.Fatal(event, err)
		}
	})
}

func signed(body []byte, id, timestamp string) (http.Header, string) {
	mac := hmac.New(sha256.New, []byte(webhookKey))
	fmt.Fprintf(mac, "%s.%s.", id, timestamp)
	mac.Write(body)
	h := http.Header{}
	h.Set("Webhook-Id", id)
	h.Set("Webhook-Timestamp", timestamp)
	h.Set("Webhook-Signature", "v1,previous v1,"+base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	return h, "whsec_" + base64.StdEncoding.EncodeToString([]byte(webhookKey))
}

func TestWebhookVerification(t *testing.T) {
	template := `{"id":"evt","api_version":"1","type":"invoice.authorized","timestamp":"2026-01-01T00:00:00Z","replay":true,"data":{"name":"Café"}}`
	now := strconv.FormatInt(time.Now().Unix(), 10)
	for _, kind := range []string{"known", "unknown", "version", "changed bytes", "bad key", "invalid data", "invalid replay", "no data", "no type", "null type", "bad event timestamp", "signed ID mismatch", "too old", "too new", "non-digits", "invalid UTF-8"} {
		t.Run(kind, func(t *testing.T) {
			body := template
			id, ts := "evt", now
			switch kind {
			case "unknown":
				body = strings.Replace(body, "invoice.authorized", "future.event", 1)
			case "version":
				body = strings.Replace(body, `"1"`, `"2"`, 1)
				body = strings.Replace(body, `{"name":"Café"}`, `["future",42]`, 1)
			case "invalid data":
				body = strings.Replace(body, `{"name":"Café"}`, `[]`, 1)
			case "invalid replay":
				body = strings.Replace(body, "true", "false", 1)
			case "no data":
				body = strings.Replace(body, `"data"`, `"metadata"`, 1)
			case "no type":
				body = strings.Replace(body, `"type"`, `"event"`, 1)
			case "null type":
				body = strings.Replace(body, `"invoice.authorized"`, `null`, 1)
			case "bad event timestamp":
				body = strings.Replace(body, "2026-01-01T00:00:00Z", "yesterday", 1)
			case "signed ID mismatch":
				id = "different"
			case "too old":
				ts = strconv.FormatInt(time.Now().Add(-6*time.Minute).Unix(), 10)
			case "too new":
				ts = strconv.FormatInt(time.Now().Add(6*time.Minute).Unix(), 10)
			case "non-digits":
				ts = "+" + now
			case "invalid UTF-8":
				body = strings.Replace(body, "Café", "\xff", 1)
			}
			h, key := signed([]byte(body), id, ts)
			if kind == "changed bytes" {
				body += " "
			}
			if kind == "bad key" {
				key = "whsec_aW5jb3JyZWN0"
			}
			e, err := VerifyWebhook([]byte(body), h, key)
			switch kind {
			case "known", "unknown", "version":
				if err != nil || e.Known != (kind == "known") || e.ID != "evt" {
					t.Fatal(e, err)
				}
				if kind == "version" && string(e.Data) != `["future",42]` {
					t.Fatal(string(e.Data))
				}
			default:
				if err == nil {
					t.Fatal("accepted invalid delivery", kind)
				}
			}
		})
	}
}
