// Package fiscalbase provides a server-side client for the public Fiscalbase v1 API.
package fiscalbase

//go:generate python3 scripts/generate.py

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/fiscalbase/sdk-go/contract"
)

// Client is safe to share between goroutines. API exposes all public v1
// operations, including streaming responses and multipart request builders.
type Client struct {
	API                 *contract.ClientWithResponses
	Account             AccountService
	Taxpayers           TaxpayerService
	Invoices            InvoiceService
	CreditNotes         CreditNoteService
	DebitNotes          DebitNoteService
	Withholdings        WithholdingService
	PurchaseSettlements PurchaseSettlementService
	DeliveryNotes       DeliveryNoteService
	Quotes              QuoteService
	Documents           DocumentService
}

type Option func(*settings) error
type settings struct {
	transport http.RoundTripper
	timeout   time.Duration
	retries   int
}

// WithTransport replaces the HTTP transport (for example, for tracing or tests).
func WithTransport(t http.RoundTripper) Option {
	return func(s *settings) error {
		if t == nil {
			return errors.New("fiscalbase: nil transport")
		}
		s.transport = t
		return nil
	}
}

// WithTimeout sets a total deadline per request, including retries and body reads.
func WithTimeout(d time.Duration) Option {
	return func(s *settings) error {
		if d <= 0 {
			return errors.New("fiscalbase: timeout must be positive")
		}
		s.timeout = d
		return nil
	}
}

// WithMaxRetries sets the number of extra attempts (0–5, default 2).
func WithMaxRetries(n int) Option {
	return func(s *settings) error {
		if n < 0 || n > 5 {
			return errors.New("fiscalbase: max retries must be 0–5")
		}
		s.retries = n
		return nil
	}
}

// New selects the Fiscalbase host from a Sandbox, test or live server key.
func New(key string, options ...Option) (*Client, error) {
	prefix, suffix, ok := strings.Cut(strings.TrimPrefix(key, "fb_"), "_")
	if !strings.HasPrefix(key, "fb_") || !ok || suffix == "" ||
		strings.IndexFunc(key, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return nil, errors.New("fiscalbase: invalid server API key")
	}
	host := "api.fiscalbase.io"
	switch prefix {
	case "sandbox":
		host = "api-sandbox.fiscalbase.io"
	case "test", "live":
	default:
		return nil, errors.New("fiscalbase: unknown key environment")
	}
	s := settings{http.DefaultTransport, 30 * time.Second, 2}
	for _, option := range options {
		if option == nil {
			return nil, errors.New("fiscalbase: nil client option")
		}
		if err := option(&s); err != nil {
			return nil, err
		}
	}
	wire := &transport{s, key, host, &http.Client{Transport: s.transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	api, err := contract.NewClientWithResponses("https://"+host, contract.WithHTTPClient(wire))
	if err != nil {
		return nil, err
	}
	return &Client{API: api,
		Account: AccountService{api}, Taxpayers: TaxpayerService{api}, Invoices: InvoiceService{api},
		CreditNotes: CreditNoteService{api}, DebitNotes: DebitNoteService{api}, Withholdings: WithholdingService{api},
		PurchaseSettlements: PurchaseSettlementService{api}, DeliveryNotes: DeliveryNoteService{api},
		Quotes: QuoteService{api}, Documents: DocumentService{api},
	}, nil
}
