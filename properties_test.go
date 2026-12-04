//go:build (darwin && arm64) || ((linux || windows) && (amd64 || arm64))

package fiscalbase

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fiscalbase/sdk-go/contract"
	"hegel.dev/go/hegel"
)

func TestRetryAfterNeverShortensBackoff(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	hegel.Test(t, func(ht *hegel.T) {
		attempt := hegel.Draw(ht, hegel.Integers(0, 5))
		seconds := hegel.Draw(ht, hegel.Integers(0, 1000))
		header := hegel.Draw(ht, hegel.SampledFrom([]string{"", "garbage", "0" + strconv.Itoa(seconds), now.Add(time.Duration(seconds) * time.Second).Format(http.TimeFormat), now.Add(-time.Hour).Format(http.TimeFormat)}))
		backoff := []time.Duration{200, 400, 800, 1600, 2000, 2000}[attempt] * time.Millisecond
		want := backoff
		if strings.HasPrefix(header, "0") || header == now.Add(time.Duration(seconds)*time.Second).Format(http.TimeFormat) {
			want = max(want, time.Duration(seconds)*time.Second)
		}
		if got := retryDelay(attempt, header, now); got != want {
			ht.Fatalf("retry %d, %q: got %v, want %v", attempt, header, got, want)
		}
	}, hegel.WithTestCases(1000), hegel.WithDatabase(""))
}

func TestProblemExtensionsAndRequestID(t *testing.T) {
	hegel.Test(t, func(ht *hegel.T) {
		value := hegel.Draw(ht, hegel.Text().MaxSize(80))
		header := hegel.Draw(ht, hegel.SampledFrom([]string{"", "header"}))
		data, _ := json.Marshal(map[string]any{"type": "future", "title": "refused", "status": 409, "request_id": "body", "new_field": value})
		c := newMock(t, func(*http.Request) (*http.Response, error) {
			r := response(422, string(data))
			if header != "" {
				r.Header.Set("X-Request-ID", header)
			}
			return r, nil
		})
		_, err := c.Quotes.Get(t.Context(), "id")
		var api *APIError
		wantID := "body"
		if header != "" {
			wantID = header
		}
		if !errors.As(err, &api) || api.StatusCode != 422 || api.Problem.Status != 409 || api.Problem.AdditionalProperties["new_field"] != value || api.RequestID != wantID || *api.Problem.RequestID != "body" {
			ht.Fatalf("lost problem details: %v", err)
		}
	}, hegel.WithTestCases(1000), hegel.WithDatabase(""))
}

func TestFutureEventPreservesData(t *testing.T) {
	hegel.Test(t, func(ht *hegel.T) {
		payload := hegel.Draw(ht, hegel.Text().MaxSize(100))
		data, err := json.Marshal(payload)
		if err != nil {
			ht.Fatal(err)
		}
		body := fmt.Appendf(nil, `{"id":"e","type":"invoice.authorized","api_version":"2","timestamp":"2026-01-01T00:00:00Z","data":%s,"DATA":"new member"}`, data)
		h, key := signed(body, "e", strconv.FormatInt(time.Now().Unix(), 10))
		event, err := VerifyWebhook(body, h, key)
		if err != nil || event.Known || !bytes.Equal(event.Data, data) || !bytes.Equal(event.Raw, body) {
			ht.Fatalf("future data changed: %q, %v", data, err)
		}
	}, hegel.WithTestCases(1000), hegel.WithDatabase(""))
}

func TestOrderKeyLengthIsMeasuredInCharacters(t *testing.T) {
	hegel.Test(t, func(ht *hegel.T) {
		count := hegel.Draw(ht, hegel.Integers(0, 300))
		char := hegel.Draw(ht, hegel.SampledFrom([]string{"x", "ñ", "世", "☕"}))
		key := strings.Repeat(char, count)
		var onWire []string
		c := newMock(t, func(r *http.Request) (*http.Response, error) {
			onWire = append(onWire, r.Header.Get("Idempotency-Key"))
			return response(201, `{"id":"same"}`), nil
		})
		_, err := c.Quotes.Convert(t.Context(), "q", contract.ConvertQuote{}, ConvertOptions{IdempotencyKey: key})
		if count == 0 || count > 255 {
			if err == nil || len(onWire) != 0 {
				ht.Fatalf("sent a %d-character key", count)
			}
		} else if err != nil || len(onWire) != 1 || onWire[0] != key {
			ht.Fatalf("did not preserve a valid %d-character key: %v", count, err)
		}
	}, hegel.WithTestCases(1000), hegel.WithDatabase(""))
}
