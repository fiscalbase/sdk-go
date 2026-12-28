package fiscalbase

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"iter"
	"net/http"

	"github.com/fiscalbase/sdk-go/contract"
)

// Result holds the decoded data and HTTP metadata from a successful call.
type Result[T any] struct {
	Data       T
	StatusCode int
	RequestID  string
	Header     http.Header
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func readResult[T any](r *http.Response, err error, parse func([]byte, *T) error) (*Result[T], error) {
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	out := &Result[T]{StatusCode: r.StatusCode, RequestID: r.Header.Get("X-Request-ID"), Header: r.Header}
	var data []byte
	if b, ok := r.Body.(*bufferedBody); ok {
		data = b.data
	} else {
		data, err = io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
	}
	if err = parse(data, &out.Data); err != nil {
		return nil, &APIError{r.StatusCode, out.RequestID, r.Header, contract.Problem{Type: "protocol_error", Title: err.Error(), Status: r.StatusCode, RequestID: optional(out.RequestID)}}
	}
	return out, nil
}

func readJSON[T any](r *http.Response, err error) (*Result[T], error) {
	return readResult(r, err, func(data []byte, target *T) error {
		if len(data) == 0 || bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
			return errors.New("expected a Fiscalbase JSON response")
		}
		return json.Unmarshal(data, target)
	})
}

func readFile(r *http.Response, err error) (*Result[[]byte], error) {
	return readResult(r, err, func(data []byte, target *[]byte) error {
		if len(data) == 0 {
			return errors.New("expected a Fiscalbase file")
		}
		*target = data
		return nil
	})
}

// AccountService reads the authenticated key's business and environment.
type AccountService struct{ api contract.ClientInterface }

// TaxpayerService looks up Ecuadorian taxpayers by RUC or cedula.
type TaxpayerService struct{ api contract.ClientInterface }

// DocumentService retrieves, lists, iterates, and downloads issued documents.
type DocumentService struct{ api contract.ClientInterface }

// QuoteService creates, sends, accepts, converts, and downloads quotes.
type QuoteService struct{ api contract.ClientInterface }

// DocumentFilters selects documents returned by [DocumentService.List] and
// [DocumentService.Iterate].
type DocumentFilters = contract.EcListDocumentsParams

// QuoteFilters selects quotes returned by [QuoteService.List].
type QuoteFilters = contract.EcListQuotesParams

// IssueOptions carries per-order issuance headers and preview verification.
// Reuse the exact same IssueOptions and request body when retrying an order.
type IssueOptions struct {
	IdempotencyKey string
	PreviewID      *string
	EmissionPoint  *string
}

// PreviewOptions selects an optional emission point header for preview calls.
type PreviewOptions struct{ EmissionPoint *string }

// CommandOptions carries an optional idempotency key for quote commands.
type CommandOptions struct{ IdempotencyKey string }

// ConvertOptions carries the required idempotency key and optional emission
// point header when converting a quote into an invoice.
type ConvertOptions struct {
	IdempotencyKey string
	EmissionPoint  *string
}

// Me returns the business, environment, and credential details for the API key.
func (s AccountService) Me(ctx context.Context) (*Result[contract.Me], error) {
	return readJSON[contract.Me](s.api.GetMe(ctx))
}

// Lookup fetches an Ecuadorian taxpayer by RUC or cedula without creating a
// contact or issuing a document.
func (s TaxpayerService) Lookup(ctx context.Context, identification string) (*Result[contract.Taxpayer], error) {
	return readJSON[contract.Taxpayer](s.api.EcGetTaxpayer(ctx, identification))
}

// Get retrieves a single document by ID as a [contract.Document] union.
func (s DocumentService) Get(ctx context.Context, id string) (*Result[contract.Document], error) {
	return readJSON[contract.Document](s.api.EcGetDocument(ctx, id))
}

// PDF downloads the rendered RIDE PDF bytes for an authorized document.
func (s DocumentService) PDF(ctx context.Context, id string) (*Result[[]byte], error) {
	return readFile(s.api.EcDownloadDocumentPDF(ctx, id))
}

// XML downloads the authorized SRI XML bytes for an authorized document.
func (s DocumentService) XML(ctx context.Context, id string) (*Result[[]byte], error) {
	return readFile(s.api.EcDownloadDocumentXML(ctx, id))
}

// List returns one page of documents matching filters and a NextCursor when
// more pages exist.
func (s DocumentService) List(ctx context.Context, filters *DocumentFilters) (*Result[contract.DocumentList], error) {
	return readJSON[contract.DocumentList](s.api.EcListDocuments(ctx, filters))
}

// Iterate snapshots the filters and reads a page only when more documents are
// requested. A listing failure is yielded once, with its original request ID.
func (s DocumentService) Iterate(ctx context.Context, filters *DocumentFilters) iter.Seq2[contract.Document, error] {
	snapshot, encodeErr := json.Marshal(filters)
	return func(yield func(contract.Document, error) bool) {
		var q DocumentFilters
		var zero contract.Document
		if encodeErr != nil {
			yield(zero, encodeErr)
			return
		}
		if err := json.Unmarshal(snapshot, &q); err != nil {
			yield(zero, err)
			return
		}
		seen := map[string]bool{}
		for {
			if q.Cursor != nil && *q.Cursor != "" {
				if seen[*q.Cursor] {
					yield(zero, errors.New("fiscalbase: repeated document cursor"))
					return
				}
				seen[*q.Cursor] = true
			}
			page, err := s.List(ctx, &q)
			if err != nil {
				yield(zero, err)
				return
			}
			for _, doc := range page.Data.Data {
				if err := ctx.Err(); err != nil {
					yield(zero, err)
					return
				}
				if !yield(doc, nil) {
					return
				}
			}
			cursor := page.Data.NextCursor.GetOrEmpty()
			if cursor == "" {
				return
			}
			q.Cursor = &cursor
		}
	}
}

func commandKey(o *CommandOptions) *string {
	if o == nil {
		return nil
	}
	return &o.IdempotencyKey
}

// Create creates a new quote (proforma) without issuing a tax document.
func (s QuoteService) Create(ctx context.Context, body contract.CreateQuote, opts *CommandOptions) (*Result[contract.Quote], error) {
	return readJSON[contract.Quote](s.api.EcCreateQuote(ctx, &contract.EcCreateQuoteParams{IdempotencyKey: commandKey(opts)}, body))
}

// Get retrieves a quote by ID.
func (s QuoteService) Get(ctx context.Context, id string) (*Result[contract.Quote], error) {
	return readJSON[contract.Quote](s.api.EcGetQuote(ctx, id))
}

// List returns one page of quotes matching filters.
func (s QuoteService) List(ctx context.Context, filters *QuoteFilters) (*Result[contract.QuoteList], error) {
	return readJSON[contract.QuoteList](s.api.EcListQuotes(ctx, filters))
}

// Update edits a draft quote by ID.
func (s QuoteService) Update(ctx context.Context, id string, body contract.UpdateQuote) (*Result[contract.Quote], error) {
	return readJSON[contract.Quote](s.api.EcUpdateQuote(ctx, id, body))
}

// Delete deletes a quote by ID and expects HTTP 204 without a body.
func (s QuoteService) Delete(ctx context.Context, id string) (*Result[struct{}], error) {
	r, err := s.api.EcDeleteQuote(ctx, id)
	return readResult(r, err, func(data []byte, _ *struct{}) error {
		if r.StatusCode != 204 || len(data) != 0 {
			return errors.New("expected HTTP 204 without a body")
		}
		return nil
	})
}

// Send emails a quote to the specified recipients or the buyer's email.
func (s QuoteService) Send(ctx context.Context, id string, body contract.SendQuote, opts *CommandOptions) (*Result[contract.Quote], error) {
	return readJSON[contract.Quote](s.api.EcSendQuote(ctx, id, &contract.EcSendQuoteParams{IdempotencyKey: commandKey(opts)}, body))
}

// Accept marks a quote as accepted by the customer without issuing an invoice.
func (s QuoteService) Accept(ctx context.Context, id string, opts *CommandOptions) (*Result[contract.Quote], error) {
	return readJSON[contract.Quote](s.api.EcAcceptQuote(ctx, id, &contract.EcAcceptQuoteParams{IdempotencyKey: commandKey(opts)}))
}

// Convert issues an invoice from an existing quote using a dedicated
// idempotency key in [ConvertOptions].
func (s QuoteService) Convert(ctx context.Context, id string, body contract.ConvertQuote, opts ConvertOptions) (*Result[contract.Invoice], error) {
	p := contract.EcConvertQuoteParams{IdempotencyKey: opts.IdempotencyKey, FiscalbaseEmissionPoint: opts.EmissionPoint}
	return readJSON[contract.Invoice](s.api.EcConvertQuote(ctx, id, &p, body))
}

// PDF downloads the rendered PDF bytes for a quote.
func (s QuoteService) PDF(ctx context.Context, id string) (*Result[[]byte], error) {
	return readFile(s.api.EcDownloadQuotePDF(ctx, id))
}
