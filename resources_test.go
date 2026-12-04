package fiscalbase

import (
	"context"
	"errors"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/fiscalbase/sdk-go/contract"
)

func testFamily[C, R, P, D any](t *testing.T, path string,
	preview func(context.Context, C, *PreviewOptions) (*Result[P], error),
	create func(context.Context, C, IssueOptions) (*Result[D], error),
	resubmit func(context.Context, string, R, string) (*Result[D], error), requests *[]*http.Request) {
	t.Helper()
	var c C
	var r R
	empty, hash := "", "preview-hash"
	if _, err := preview(t.Context(), c, &PreviewOptions{EmissionPoint: &empty}); err != nil {
		t.Fatal(err)
	}
	if _, err := create(t.Context(), c, IssueOptions{"order", &hash, &empty, &empty, &empty}); err != nil {
		t.Fatal(err)
	}
	if _, err := resubmit(t.Context(), "doc", r, "correction"); err != nil {
		t.Fatal(err)
	}
	seen := *requests
	for i, suffix := range []string{"/preview", "", "/doc/resubmit"} {
		req := seen[i]
		if req.Method != "POST" || req.URL.Path != "/v1/ec/"+path+suffix {
			t.Fatal(req.Method, req.URL)
		}
		if i < 2 && !slices.Equal(req.Header.Values("Fiscalbase-Emission-Point"), []string{""}) {
			t.Fatalf("lost explicit empty emission point: %v", req.Header)
		}
	}
	if seen[1].Header.Get("Idempotency-Key") != "order" || seen[1].URL.Query().Get("preview_id") != hash || seen[2].Header.Get("Idempotency-Key") != "correction" {
		t.Fatal("wrong issuance inputs")
	}
	for _, h := range []string{"Fiscalbase-Cash-Shift", "Fiscalbase-Draft"} {
		if !slices.Equal(seen[1].Header.Values(h), []string{""}) {
			t.Fatal(h)
		}
	}
	if _, err := create(t.Context(), c, IssueOptions{}); err == nil {
		t.Fatal("missing key accepted")
	}
	if _, err := resubmit(t.Context(), "doc", r, ""); err == nil {
		t.Fatal("missing correction key accepted")
	}
	if len(*requests) != 3 {
		t.Fatal("sent invalid key")
	}
	*requests = nil
}

func TestDocumentFamilies(t *testing.T) {
	var seen []*http.Request
	c := newMock(t, func(r *http.Request) (*http.Response, error) {
		seen = append(seen, r)
		return response(200, "{}"), nil
	})
	testFamily(t, "invoices", c.Invoices.Preview, c.Invoices.Create, c.Invoices.Resubmit, &seen)
	testFamily(t, "credit-notes", c.CreditNotes.Preview, c.CreditNotes.Create, c.CreditNotes.Resubmit, &seen)
	testFamily(t, "debit-notes", c.DebitNotes.Preview, c.DebitNotes.Create, c.DebitNotes.Resubmit, &seen)
	testFamily(t, "delivery-notes", c.DeliveryNotes.Preview, c.DeliveryNotes.Create, c.DeliveryNotes.Resubmit, &seen)
	testFamily(t, "purchase-settlements", c.PurchaseSettlements.Preview, c.PurchaseSettlements.Create, c.PurchaseSettlements.Resubmit, &seen)
	testFamily(t, "withholdings", c.Withholdings.Preview, c.Withholdings.Create, c.Withholdings.Resubmit, &seen)
	if _, err := c.Invoices.Returnable(t.Context(), "id"); err != nil || seen[0].URL.Path != "/v1/ec/invoices/id/returnable" {
		t.Fatal(err)
	}
}

func TestQuotes(t *testing.T) {
	var sequence []string
	c := newMock(t, func(r *http.Request) (*http.Response, error) {
		sequence = append(sequence, r.Method+" "+r.URL.RequestURI())
		switch {
		case r.Method == "DELETE":
			return response(204, ""), nil
		case strings.HasSuffix(r.URL.Path, "/pdf"):
			return response(200, "%PDF-1"), nil
		default:
			return response(200, `{"id":"id"}`), nil
		}
	})
	ctx := t.Context()
	opts := &CommandOptions{"quote"}
	if _, err := c.Quotes.Create(ctx, contract.CreateQuote{}, opts); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Quotes.List(ctx, &QuoteFilters{Status: []contract.EcListQuotesParamsStatus{"sent", "accepted"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Quotes.Get(ctx, "id"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Quotes.Update(ctx, "id", contract.UpdateQuote{}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Quotes.Send(ctx, "id", contract.SendQuote{}, opts); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Quotes.Accept(ctx, "id", opts); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Quotes.Duplicate(ctx, "id", opts); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Quotes.Convert(ctx, "id", contract.ConvertQuote{}, ConvertOptions{IdempotencyKey: "convert"}); err != nil {
		t.Fatal(err)
	}
	if r, err := c.Quotes.PDF(ctx, "id"); err != nil || string(r.Data) != "%PDF-1" {
		t.Fatal(err)
	}
	if _, err := c.Quotes.Delete(ctx, "id"); err != nil {
		t.Fatal(err)
	}
	expected := []string{"POST /v1/ec/quotes", "GET /v1/ec/quotes?status=sent&status=accepted", "GET /v1/ec/quotes/id", "PATCH /v1/ec/quotes/id", "POST /v1/ec/quotes/id/send", "POST /v1/ec/quotes/id/accept", "POST /v1/ec/quotes/id/duplicate", "POST /v1/ec/quotes/id/convert", "GET /v1/ec/quotes/id/pdf", "DELETE /v1/ec/quotes/id"}
	if !slices.Equal(expected, sequence) {
		t.Fatal(sequence)
	}
}

func TestLookupAndFiles(t *testing.T) {
	c := newMock(t, func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/v1/ec/taxpayers/0123456789":
			return response(200, `{"name":"Ejemplo","registration":null}`), nil
		case "/v1/ec/documents/doc/pdf":
			return response(200, "%PDF\x00\xff"), nil
		case "/v1/ec/documents/doc/xml":
			return response(200, "<xml/>"), nil
		case "/v1/ec/documents/doc":
			return response(200, `{"id":"doc","type":"invoice","status":"new_future_state"}`), nil
		default:
			t.Fatal(r.URL.Path)
			return nil, nil
		}
	})
	x, err := c.Taxpayers.Lookup(t.Context(), "0123456789")
	if err != nil || x.Data.Name != "Ejemplo" || !x.Data.Registration.IsNull() {
		t.Fatal(err)
	}
	pdf, err := c.Documents.PDF(t.Context(), "doc")
	if err != nil || string(pdf.Data) != "%PDF\x00\xff" {
		t.Fatal(err)
	}
	xml, err := c.Documents.XML(t.Context(), "doc")
	if err != nil || string(xml.Data) != "<xml/>" {
		t.Fatal(err)
	}
	doc, err := c.Documents.Get(t.Context(), "doc")
	if err != nil {
		t.Fatal(err)
	}
	invoice, err := doc.Data.AsInvoice()
	if err != nil || invoice.Status != "new_future_state" {
		t.Fatal(err)
	}
}

func TestDocumentIteration(t *testing.T) {
	meta := contract.Metadata{"C++ &/ñ": "a+b"}
	filters := DocumentFilters{Status: []contract.EcListDocumentsParamsStatus{"authorized", "pending"}, Metadata: &meta}
	calls := 0
	c := newMock(t, func(r *http.Request) (*http.Response, error) {
		calls++
		q := r.URL.Query()
		if !reflect.DeepEqual(q["status"], []string{"authorized", "pending"}) || q.Get("metadata[C++ &/ñ]") != "a+b" {
			t.Fatal(q)
		}
		if calls%2 == 1 {
			if q.Has("cursor") {
				t.Fatal(q)
			}
			return response(200, `{"data":[{"id":"1"}],"next_cursor":"A+/=="}`), nil
		}
		if q.Get("cursor") != "A+/==" {
			t.Fatal(q)
		}
		return response(200, `{"data":[{"id":"2"}],"next_cursor":null}`), nil
	})
	iter := c.Documents.Iterate(t.Context(), &filters)
	filters.Status[0] = "changed"
	meta["C++ &/ñ"] = "changed"
	if calls != 0 {
		t.Fatal("eager fetch")
	}
	var ids []string
	for doc, err := range iter {
		if err != nil {
			t.Fatal(err)
		}
		inv, err := doc.AsInvoice()
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, inv.ID)
	}
	if !slices.Equal(ids, []string{"1", "2"}) {
		t.Fatal(ids)
	}
	for _, err := range iter {
		if err != nil {
			t.Fatal(err)
		}
		break
	}
	if calls != 3 {
		t.Fatal("prefetched after break")
	}
}

func TestIterationErrors(t *testing.T) {
	c := newMock(t, func(r *http.Request) (*http.Response, error) {
		return response(200, `{"data":[{},{}],"next_cursor":"repeat"}`), nil
	})
	var got int
	for _, err := range c.Documents.Iterate(t.Context(), &DocumentFilters{Cursor: optional("repeat")}) {
		if err != nil {
			if !strings.Contains(err.Error(), "repeated") {
				t.Fatal(err)
			}
			break
		}
		got++
	}
	if got != 2 {
		t.Fatal(got)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	got = 0
	for _, err := range c.Documents.Iterate(ctx, nil) {
		if err != nil {
			if !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
			break
		}
		got++
		cancel()
	}
	if got != 1 {
		t.Fatal(got)
	}
}

type brokenBody struct{ io.Reader }

func (brokenBody) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }
func (brokenBody) Close() error             { return nil }
