package fiscalbase

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/fiscalbase/sdk-go/contract"
)

// Exercise net/http's actual body reader: a server can commit an invoice,
// send its success headers, then drop the connection before the JSON arrives.
func TestTruncatedHTTPResponse(t *testing.T) {
	type received struct{ body, key, path string }
	var requests []received
	var mu sync.Mutex
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		mu.Lock()
		requests = append(requests, received{string(body), r.Header.Get("Idempotency-Key"), r.URL.RequestURI()})
		first := len(requests) == 1
		mu.Unlock()
		if first {
			w.Header().Set("Content-Length", "128")
			w.WriteHeader(http.StatusCreated)
			io.WriteString(w, "{")
			return
		}
		w.Header().Set("X-Request-ID", "retried")
		w.WriteHeader(http.StatusCreated)
		io.WriteString(w, `{"id":"same"}`)
	}))
	defer server.Close()
	local, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	client := newMock(t, func(r *http.Request) (*http.Response, error) {
		wire := r.Clone(r.Context())
		wire.URL.Host = local.Host
		wire.Host = local.Host
		return server.Client().Transport.RoundTrip(wire)
	})
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	res, err := client.Quotes.Convert(ctx, "quote", contract.ConvertQuote{}, ConvertOptions{IdempotencyKey: "convert-quote"})
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if res.Data.ID != "same" || res.RequestID != "retried" || len(requests) != 2 {
		t.Fatal(res)
	}
	a, b := requests[0], requests[1]
	if a != b || a.key != "convert-quote" || a.body != "{}" || a.path != "/v1/ec/quotes/quote/convert" {
		t.Fatal(a, b)
	}
}

func TestRetryAfter(t *testing.T) {
	for _, status := range []int{429, 500, 502, 503, 504} {
		for _, httpDate := range []bool{false, true} {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				var calls int
				c := newMock(t, func(*http.Request) (*http.Response, error) {
					calls++
					if calls == 2 {
						return response(200, "{}"), nil
					}
					r := response(status, "")
					header := "2"
					if httpDate {
						header = start.Add(2 * time.Second).UTC().Format(http.TimeFormat)
					}
					r.Header.Set("Retry-After", header)
					return r, nil
				})
				_, err := c.Account.Me(t.Context())
				if err != nil || calls != 2 || time.Since(start) != 2*time.Second {
					t.Fatal(status, calls, err, time.Since(start))
				}
			})
		}
	}
}

func TestStableRetry(t *testing.T) {
	for _, failure := range []string{"disconnect", "truncated success", "conflict", "unavailable"} {
		t.Run(failure, func(t *testing.T) {
			t.Parallel()
			type attempt struct {
				URL, Body string
				Header    http.Header
			}
			var sent []attempt
			c := newMock(t, func(r *http.Request) (*http.Response, error) {
				data, err := io.ReadAll(r.Body)
				if err != nil {
					t.Fatal(err)
				}
				sent = append(sent, attempt{r.URL.String(), string(data), r.Header.Clone()})
				if len(sent) == 1 {
					switch failure {
					case "disconnect":
						return nil, io.EOF
					case "truncated success":
						resp := response(201, "")
						resp.Body = brokenBody{}
						return resp, nil
					case "conflict":
						return response(409, `{"type":"conflict","code":"idempotency_key_in_progress","title":"Working","status":409}`), nil
					case "unavailable":
						return response(503, "proxy error"), nil
					}
				}
				resp := response(201, `{"id":"one"}`)
				resp.Header.Set("X-Request-ID", "trace")
				return resp, nil
			})
			opts := IssueOptions{"order-7", optional("hash"), optional("draft"), optional("none"), optional("emitter")}
			r, err := c.CreditNotes.Create(t.Context(), CreateCreditNote{Reason: "Devolución"}, opts)
			if err != nil {
				t.Fatal(err)
			}
			if len(sent) != 2 || !reflect.DeepEqual(sent[0], sent[1]) {
				t.Fatal(sent)
			}
			a := sent[0]
			if a.Header.Get("Idempotency-Key") != "order-7" || !strings.Contains(a.Body, `"reason":"Devolución"`) || !strings.HasSuffix(a.URL, "?preview_id=hash") {
				t.Fatal(a)
			}
			if r.Data.ID != "one" || r.RequestID != "trace" || r.StatusCode != 201 {
				t.Fatal(r)
			}
		})
	}
}

func TestNoUnsafeRetry(t *testing.T) {
	for _, kind := range []string{"unkeyed", "bodyless", "patch", "upload", "reused", "redirect", "long wait"} {
		t.Run(kind, func(t *testing.T) {
			calls := 0
			c := newMock(t, func(r *http.Request) (*http.Response, error) {
				calls++
				resp := response(503, "down")
				switch kind {
				case "reused":
					resp = response(409, `{"type":"conflict","title":"Conflict","status":409,"code":"idempotency_key_reused"}`)
				case "redirect":
					resp = response(307, "")
					resp.Header.Set("Location", "https://other.example/")
				case "long wait":
					resp.Header.Set("Retry-After", "9999999999999999999999999999")
				}
				return resp, nil
			})
			var err error
			switch kind {
			case "unkeyed":
				_, err = c.Quotes.Create(t.Context(), contract.CreateQuote{}, nil)
			case "bodyless":
				_, err = c.Quotes.Accept(t.Context(), "q", &CommandOptions{"save"})
			case "patch":
				_, err = c.Quotes.Update(t.Context(), "q", contract.UpdateQuote{})
			case "upload":
				_, err = c.API.EcCreateImportWithBody(t.Context(), &contract.EcCreateImportParams{IdempotencyKey: optional("upload")}, "multipart/form-data; boundary=x", strings.NewReader("stream"))
			case "reused":
				_, err = c.Quotes.Convert(t.Context(), "q", contract.ConvertQuote{}, ConvertOptions{IdempotencyKey: "save"})
			default:
				_, err = c.Account.Me(t.Context())
			}
			var api *APIError
			if !errors.As(err, &api) || calls != 1 {
				t.Fatalf("calls %d, error %v", calls, err)
			}
		})
	}
}

func TestErrors(t *testing.T) {
	for _, test := range []struct {
		status                 int
		body, header, kind, id string
	}{
		{503, "unavailable", "trace", "http_error", "trace"},
		{404, `{"type":"not_found","status":404,"title":"Unknown","request_id":"body","extra":"keep"}`, "", "not_found", "body"},
		{404, `{"type":"not_found","status":404,"title":"Unknown","request_id":"body","extra":"keep"}`, "header", "not_found", "header"},
		{422, `{"status":null,"title":"Invalid","type":"wrong"}`, "", "http_error", ""},
		{201, "", "empty", "protocol_error", "empty"},
		{200, "null", "null", "protocol_error", "null"},
		{200, "{", "bad", "protocol_error", "bad"},
	} {
		c := newMock(t, func(*http.Request) (*http.Response, error) {
			r := response(test.status, test.body)
			if test.header != "" {
				r.Header.Set("X-Request-ID", test.header)
			}
			return r, nil
		}, WithMaxRetries(0))
		result, err := c.Taxpayers.Lookup(t.Context(), "1790012345001")
		var api *APIError
		if result != nil || !errors.As(err, &api) || api.RequestID != test.id || api.Problem.Type != test.kind || api.StatusCode != test.status {
			t.Fatalf("%+v: %v", test, err)
		}
		if api.Problem.Type == "not_found" && (api.Problem.AdditionalProperties["extra"] != "keep" || *api.Problem.RequestID != "body") {
			t.Fatal(api)
		}
	}
}

func TestCancellationAndBudget(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	calls := 0
	c := newMock(t, func(*http.Request) (*http.Response, error) { calls++; return nil, io.EOF }, WithTimeout(25*time.Millisecond))
	if _, err := c.Account.Me(ctx); !errors.Is(err, context.Canceled) || calls != 0 {
		t.Fatal(err, calls)
	}
	if _, err := c.Account.Me(t.Context()); !errors.Is(err, context.DeadlineExceeded) || calls != 1 {
		t.Fatal(err, calls)
	}

	ctx, cancel = context.WithCancel(t.Context())
	start := make(chan struct{})
	c = newMock(t, func(*http.Request) (*http.Response, error) { close(start); return response(503, ""), nil })
	done := make(chan error, 1)
	go func() { _, err := c.Account.Me(ctx); done <- err }()
	<-start
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancellation did not interrupt wait")
	}
}

func TestStream(t *testing.T) {
	reader, writer := io.Pipe()
	defer writer.Close()
	var streamCtx context.Context
	c := newMock(t, func(r *http.Request) (*http.Response, error) {
		streamCtx = r.Context()
		res := response(200, "")
		res.Header.Set("Content-Type", "text/event-stream")
		res.Body = reader
		return res, nil
	})
	r, err := c.API.StreamEvents(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if streamCtx.Err() != nil {
		t.Fatal(streamCtx.Err())
	}
	r.Body.Close()
	if !errors.Is(streamCtx.Err(), context.Canceled) {
		t.Fatal("closing the stream did not release its context")
	}
}
