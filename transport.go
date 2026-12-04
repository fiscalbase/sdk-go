package fiscalbase

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/fiscalbase/sdk-go/contract"
)

type transport struct {
	settings
	key, host string
	http      *http.Client
}

// APIError describes either an HTTP failure or an unexpected success payload.
// StatusCode is the actual HTTP status. Problem preserves the server's fields,
// including its original request_id and extension members.
type APIError struct {
	StatusCode int
	RequestID  string
	Header     http.Header
	Problem    contract.Problem
}

func (e *APIError) Error() string {
	message := fmt.Sprintf("fiscalbase: HTTP %d: %s", e.StatusCode, e.Problem.Title)
	if e.RequestID != "" {
		message += " (request " + e.RequestID + ")"
	}
	return message
}

func apiError(r *http.Response, data []byte) *APIError {
	id := r.Header.Get("X-Request-ID")
	var p contract.Problem
	// Decode required fields separately: JSON null is otherwise accepted by
	// encoding/json for Go strings and integers.
	var shape struct {
		Type, Title *string
		Status      *int
	}
	if json.Unmarshal(data, &shape) != nil || shape.Type == nil || shape.Title == nil || shape.Status == nil || json.Unmarshal(data, &p) != nil {
		title := http.StatusText(r.StatusCode)
		if title == "" {
			title = fmt.Sprintf("HTTP %d", r.StatusCode)
		}
		p = contract.Problem{Type: "http_error", Title: title, Status: r.StatusCode, RequestID: optional(id)}
	}
	if id == "" && p.RequestID != nil {
		id = *p.RequestID
	}
	return &APIError{r.StatusCode, id, r.Header, p}
}

func validateKey(r *http.Request) error {
	key := r.Header.Get("Idempotency-Key")
	if key != "" || len(r.Header.Values("Idempotency-Key")) != 0 {
		if key == "" || strings.TrimSpace(key) != key || utf8.RuneCountInString(key) > 255 || strings.IndexFunc(key, unicode.IsControl) >= 0 || len(r.Header.Values("Idempotency-Key")) != 1 {
			return errors.New("fiscalbase: expected one stable idempotency key of 1–255 characters")
		}
		return nil
	}
	if r.Method == "POST" {
		for _, pattern := range requiredKeyPaths {
			if ok, _ := path.Match(pattern, r.URL.EscapedPath()); ok {
				return errors.New("fiscalbase: idempotency key required")
			}
		}
	}
	return nil
}

func retryStatus(e *APIError, data []byte) bool {
	switch e.StatusCode {
	case 429, 500, 502, 503, 504:
		return true
	case 409:
		var reason struct {
			Code string `json:"code"`
		}
		return json.Unmarshal(data, &reason) == nil && reason.Code == "idempotency_key_in_progress"
	}
	return false
}

func retryDelay(attempt int, header string, now time.Time) time.Duration {
	delay := min(200*time.Millisecond<<attempt, 2*time.Second)
	if header == "" {
		return delay
	}
	if strings.Trim(header, "0123456789") == "" {
		seconds, err := strconv.ParseUint(header, 10, 64)
		const maxDelay = time.Duration(1<<63 - 1)
		if err != nil || seconds > uint64(maxDelay/time.Second) {
			return maxDelay
		}
		return max(delay, time.Duration(seconds)*time.Second)
	}
	if date, err := http.ParseTime(header); err == nil {
		return max(delay, date.Sub(now))
	}
	return delay
}

// cancelBody keeps the request deadline active until the caller closes the SSE stream.
type cancelBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

type bufferedBody struct {
	*bytes.Reader
	data []byte
}

func (*bufferedBody) Close() error { return nil }

func (b *cancelBody) Close() error { b.cancel(); return b.ReadCloser.Close() }

func (t *transport) Do(request *http.Request) (*http.Response, error) {
	// net/http closes bodies it receives. We own the body on a local
	// refusal or cancellation before the first request is sent.
	sent := false
	defer func() {
		if !sent && request.Body != nil {
			request.Body.Close()
		}
	}()
	if request.URL.Scheme != "https" || request.URL.Host != t.host || request.URL.Opaque != "" || request.URL.User != nil || (request.Host != "" && request.Host != t.host) {
		return nil, errors.New("fiscalbase: request origin does not match the API key")
	}
	if err := validateKey(request); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(request.Context(), t.timeout)
	streaming := false
	defer func() {
		if !streaming {
			cancel()
		}
	}()
	r := request.Clone(ctx)
	r.Header.Set("Authorization", "Bearer "+t.key)
	typ, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	read := (r.Method == "GET" || r.Method == "HEAD") && (r.Body == nil || r.Body == http.NoBody || r.GetBody != nil)
	keyedJSON := r.Method == "POST" && r.Header.Get("Idempotency-Key") != "" && typ == "application/json" && r.GetBody != nil && r.Body != nil && r.Body != http.NoBody
	retryable := read || keyedJSON
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		next := r.Clone(ctx)
		if attempt > 0 && r.GetBody != nil {
			var err error
			next.Body, err = r.GetBody()
			if err != nil {
				return nil, err
			}
		}
		// Keep replay decisions here. net/http otherwise treats every keyed
		// request with a rewindable body (including multipart) as replayable.
		next.GetBody = nil
		if !read && next.Header.Get("Idempotency-Key") != "" && (next.Body == nil || next.Body == http.NoBody) {
			next.Body = io.NopCloser(http.NoBody)
		}
		sent = true
		resp, err := t.http.Do(next)
		var failure *APIError
		var retryAfter string
		if err == nil {
			if ctx.Err() != nil {
				resp.Body.Close()
				return nil, ctx.Err()
			}
			media, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
			if resp.StatusCode/100 == 2 && r.Method == "GET" && r.URL.Path == "/v1/events" && media == "text/event-stream" {
				resp.Body = &cancelBody{resp.Body, cancel}
				streaming = true
				return resp, nil
			}
			data, readErr := io.ReadAll(resp.Body)
			resp.Body.Close()
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if readErr != nil && resp.StatusCode/100 == 2 {
				err = readErr
			} else if resp.StatusCode/100 == 2 {
				resp.Body = &bufferedBody{bytes.NewReader(data), data}
				return resp, nil
			} else {
				failure = apiError(resp, data)
				err = failure
				if !retryStatus(failure, data) {
					return nil, err
				}
				retryAfter = resp.Header.Get("Retry-After")
			}
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if !retryable || attempt >= t.retries || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}
		delay := retryDelay(attempt, retryAfter, time.Now())
		deadline, _ := ctx.Deadline()
		if failure != nil && delay >= time.Until(deadline) {
			return nil, failure
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}
