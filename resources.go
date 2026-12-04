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

type AccountService struct{ api contract.ClientInterface }
type TaxpayerService struct{ api contract.ClientInterface }
type DocumentService struct{ api contract.ClientInterface }
type QuoteService struct{ api contract.ClientInterface }
type DocumentFilters = contract.EcListDocumentsParams
type QuoteFilters = contract.EcListQuotesParams

// IssueOptions must be reused unchanged when retrying an order.
type IssueOptions struct {
	IdempotencyKey string
	PreviewID      *string
	Draft          *string
	CashShift      *string
	EmissionPoint  *string
}
type PreviewOptions struct{ EmissionPoint *string }
type CommandOptions struct{ IdempotencyKey string }
type ConvertOptions struct {
	IdempotencyKey           string
	CashShift, EmissionPoint *string
}

func (s AccountService) Me(ctx context.Context) (*Result[contract.Me], error) {
	return readJSON[contract.Me](s.api.GetMe(ctx))
}
func (s TaxpayerService) Lookup(ctx context.Context, identification string) (*Result[contract.Taxpayer], error) {
	return readJSON[contract.Taxpayer](s.api.EcGetTaxpayer(ctx, identification))
}
func (s InvoiceService) Returnable(ctx context.Context, id string) (*Result[contract.Returnable], error) {
	return readJSON[contract.Returnable](s.api.EcGetInvoiceReturnable(ctx, id))
}
func (s DocumentService) Get(ctx context.Context, id string) (*Result[contract.Document], error) {
	return readJSON[contract.Document](s.api.EcGetDocument(ctx, id))
}
func (s DocumentService) PDF(ctx context.Context, id string) (*Result[[]byte], error) {
	return readFile(s.api.EcDownloadDocumentPDF(ctx, id))
}
func (s DocumentService) XML(ctx context.Context, id string) (*Result[[]byte], error) {
	return readFile(s.api.EcDownloadDocumentXML(ctx, id))
}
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

func (s QuoteService) Create(ctx context.Context, body contract.CreateQuote, opts *CommandOptions) (*Result[contract.Quote], error) {
	return readJSON[contract.Quote](s.api.EcCreateQuote(ctx, &contract.EcCreateQuoteParams{IdempotencyKey: commandKey(opts)}, body))
}
func (s QuoteService) Get(ctx context.Context, id string) (*Result[contract.Quote], error) {
	return readJSON[contract.Quote](s.api.EcGetQuote(ctx, id))
}
func (s QuoteService) List(ctx context.Context, filters *QuoteFilters) (*Result[contract.QuoteList], error) {
	return readJSON[contract.QuoteList](s.api.EcListQuotes(ctx, filters))
}
func (s QuoteService) Update(ctx context.Context, id string, body contract.UpdateQuote) (*Result[contract.Quote], error) {
	return readJSON[contract.Quote](s.api.EcUpdateQuote(ctx, id, body))
}
func (s QuoteService) Delete(ctx context.Context, id string) (*Result[struct{}], error) {
	r, err := s.api.EcDeleteQuote(ctx, id)
	return readResult(r, err, func(data []byte, _ *struct{}) error {
		if r.StatusCode != 204 || len(data) != 0 {
			return errors.New("expected HTTP 204 without a body")
		}
		return nil
	})
}
func (s QuoteService) Send(ctx context.Context, id string, body contract.SendQuote, opts *CommandOptions) (*Result[contract.Quote], error) {
	return readJSON[contract.Quote](s.api.EcSendQuote(ctx, id, &contract.EcSendQuoteParams{IdempotencyKey: commandKey(opts)}, body))
}
func (s QuoteService) Accept(ctx context.Context, id string, opts *CommandOptions) (*Result[contract.Quote], error) {
	return readJSON[contract.Quote](s.api.EcAcceptQuote(ctx, id, &contract.EcAcceptQuoteParams{IdempotencyKey: commandKey(opts)}))
}
func (s QuoteService) Duplicate(ctx context.Context, id string, opts *CommandOptions) (*Result[contract.Quote], error) {
	return readJSON[contract.Quote](s.api.EcDuplicateQuote(ctx, id, &contract.EcDuplicateQuoteParams{IdempotencyKey: commandKey(opts)}))
}
func (s QuoteService) Convert(ctx context.Context, id string, body contract.ConvertQuote, opts ConvertOptions) (*Result[contract.Invoice], error) {
	p := contract.EcConvertQuoteParams{IdempotencyKey: opts.IdempotencyKey, FiscalbaseCashShift: opts.CashShift, FiscalbaseEmissionPoint: opts.EmissionPoint}
	return readJSON[contract.Invoice](s.api.EcConvertQuote(ctx, id, &p, body))
}
func (s QuoteService) PDF(ctx context.Context, id string) (*Result[[]byte], error) {
	return readFile(s.api.EcDownloadQuotePDF(ctx, id))
}
