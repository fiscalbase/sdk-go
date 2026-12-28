# Fiscalbase Go SDK Workflows

Copy-pasteable Go recipes for the Fiscalbase v1 API (`github.com/fiscalbase/sdk-go`, Go 1.26.1+). Every example uses explicit imports, `fiscalbase.New(key, opts...)`, and verified symbols from `github.com/fiscalbase/sdk-go/contract`.

## Install and Environments

```sh
go get github.com/fiscalbase/sdk-go
```

`fiscalbase.New` inspects the key prefix and routes automatically:

- `fb_sandbox_` routes to `https://api-sandbox.fiscalbase.io` (simulator, no tax validity)
- `fb_test_` routes to `https://api.fiscalbase.io` (SRI testing environment)
- `fb_live_` routes to `https://api.fiscalbase.io` (SRI production environment)

## Client Options and Account Identity

Configure per-request timeout (default 30s), automatic retry attempts (0 to 5, default 2), and a custom `http.RoundTripper` for instrumentation or testing. Call `client.Account.Me` to verify the active business and environment.

```go
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	fiscalbase "github.com/fiscalbase/sdk-go"
)

func main() {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConnsPerHost = 10

	client, err := fiscalbase.New(
		os.Getenv("FISCALBASE_API_KEY"),
		fiscalbase.WithTimeout(15*time.Second),
		fiscalbase.WithMaxRetries(2),
		fiscalbase.WithTransport(transport),
	)
	if err != nil {
		log.Fatal(err)
	}

	me, err := client.Account.Me(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(me.Data.Business.LegalName, me.Data.Business.RUC, me.Data.Environment)
}
```

## Taxpayer RUC and Cedula Lookup

Pass the RUC (13 digits) or cedula (10 digits) as a string to preserve leading zeros. Read nullable SRI registration data with `Registration.Get()`.

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	fiscalbase "github.com/fiscalbase/sdk-go"
)

func main() {
	client, err := fiscalbase.New(os.Getenv("FISCALBASE_API_KEY"))
	if err != nil {
		log.Fatal(err)
	}

	found, err := client.Taxpayers.Lookup(context.Background(), "1790012345001")
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("Name:", found.Data.Name, "Stale:", found.Data.Stale)
	if reg, err := found.Data.Registration.Get(); err == nil {
		fmt.Println("Status:", reg.Status, "Type:", reg.Type)
	}
}
```

## Invoice Preview and Issuance (Final Consumer and RUC Buyer)

Populate OpenAPI `oneOf` fields with `From*` union methods (`FromFinalConsumerBuyer`, `FromRUCBuyer`, `FromInvoiceIVAInput`). Send quantities and unit prices as decimal strings, preview first, then pass the preview's `PreviewID` and a stable per-order `IdempotencyKey` in `fiscalbase.IssueOptions`.

### Final Consumer Invoice

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	fiscalbase "github.com/fiscalbase/sdk-go"
	"github.com/fiscalbase/sdk-go/contract"
)

func main() {
	client, err := fiscalbase.New(os.Getenv("FISCALBASE_API_KEY"))
	if err != nil {
		log.Fatal(err)
	}

	var req fiscalbase.CreateInvoice
	if err := req.Buyer.FromFinalConsumerBuyer(contract.FinalConsumerBuyer{
		IdentificationType: "consumidor_final",
	}); err != nil {
		log.Fatal(err)
	}

	var iva contract.InvoiceTaxInput
	if err := iva.FromInvoiceIVAInput(contract.InvoiceIVAInput{
		Type: "iva",
		Rate: "iva_15",
	}); err != nil {
		log.Fatal(err)
	}

	req.Lines = []contract.InvoiceLineInput{{
		Description: "Coffee",
		Quantity:    "1",
		UnitPrice:   "3.50",
		Taxes:       []contract.InvoiceTaxInput{iva},
	}}
	req.Payments = []contract.InvoicePaymentInput{{Method: "sin_sistema_financiero"}}

	ctx := context.Background()
	preview, err := client.Invoices.Preview(ctx, req, nil)
	if err != nil {
		log.Fatal(err)
	}

	invoice, err := client.Invoices.Create(ctx, req, fiscalbase.IssueOptions{
		IdempotencyKey: "order-5001",
		PreviewID:      &preview.Data.PreviewID,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(invoice.Data.ID, invoice.Data.Number, invoice.Data.Status)
}
```

### RUC Buyer Invoice with Explicit Emission Point

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	fiscalbase "github.com/fiscalbase/sdk-go"
	"github.com/fiscalbase/sdk-go/contract"
)

func main() {
	client, err := fiscalbase.New(os.Getenv("FISCALBASE_API_KEY"))
	if err != nil {
		log.Fatal(err)
	}

	email := "billing@customer.ec"
	address := "Av. Amazonas N34-120, Quito"
	sku := "SKU-1"
	emissionPoint := "001-002"

	var req fiscalbase.CreateInvoice
	if err := req.Buyer.FromRUCBuyer(contract.RUCBuyer{
		IdentificationType: "ruc",
		Identification:     "1790012345001",
		Name:               "CLIENTE FISCALBASE S.A.",
		Email:              &email,
		Address:            &address,
	}); err != nil {
		log.Fatal(err)
	}

	var iva contract.InvoiceTaxInput
	if err := iva.FromInvoiceIVAInput(contract.InvoiceIVAInput{
		Type: "iva",
		Rate: "iva_15",
	}); err != nil {
		log.Fatal(err)
	}

	req.Lines = []contract.InvoiceLineInput{{
		Code:        &sku,
		Description: "Hammer drill",
		Quantity:    "2",
		UnitPrice:   "120.00",
		Taxes:       []contract.InvoiceTaxInput{iva},
	}}
	req.Payments = []contract.InvoicePaymentInput{{Method: "otros_sistema_financiero"}}

	ctx := context.Background()
	preview, err := client.Invoices.Preview(ctx, req, &fiscalbase.PreviewOptions{
		EmissionPoint: &emissionPoint,
	})
	if err != nil {
		log.Fatal(err)
	}

	invoice, err := client.Invoices.Create(ctx, req, fiscalbase.IssueOptions{
		IdempotencyKey: "order-5002",
		PreviewID:      &preview.Data.PreviewID,
		EmissionPoint:  &emissionPoint,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(invoice.Data.ID, invoice.Data.Number, invoice.Data.Total)
}
```

## Credit Notes

Reference an authorized Fiscalbase invoice via `FromDocumentReference` and specify credited items by product `Code` and `Quantity` via `FromCreditedLine`.

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	fiscalbase "github.com/fiscalbase/sdk-go"
	"github.com/fiscalbase/sdk-go/contract"
)

func main() {
	client, err := fiscalbase.New(os.Getenv("FISCALBASE_API_KEY"))
	if err != nil {
		log.Fatal(err)
	}

	var req fiscalbase.CreateCreditNote
	req.Reason = "Return of 1 damaged unit"
	if err := req.ModifiedDocument.FromDocumentReference(contract.DocumentReference{
		DocumentID: "0192f3a0-0001-7000-8000-000000000010",
	}); err != nil {
		log.Fatal(err)
	}

	var line contract.CreateCreditNote_Lines
	if err := line.FromCreditedLine(contract.CreditedLine{
		Code:     "SKU-1",
		Quantity: "1",
	}); err != nil {
		log.Fatal(err)
	}
	req.Lines = []contract.CreateCreditNote_Lines{line}

	ctx := context.Background()
	preview, err := client.CreditNotes.Preview(ctx, req, nil)
	if err != nil {
		log.Fatal(err)
	}

	cn, err := client.CreditNotes.Create(ctx, req, fiscalbase.IssueOptions{
		IdempotencyKey: "cn-order-5002-1",
		PreviewID:      &preview.Data.PreviewID,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(cn.Data.ID, cn.Data.Number, cn.Data.Total)
}
```

## Quotes and Conversion to Invoice

Quotes do not consume SRI numbering until converted via `client.Quotes.Convert` with its own `ConvertOptions.IdempotencyKey`. Read the back-reference on the created invoice via `QuoteID.Get()`.

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	fiscalbase "github.com/fiscalbase/sdk-go"
	"github.com/fiscalbase/sdk-go/contract"
	"github.com/oapi-codegen/runtime/types"
)

func main() {
	client, err := fiscalbase.New(os.Getenv("FISCALBASE_API_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()

	quote, err := client.Quotes.Create(ctx, contract.CreateQuote{
		ValidUntil: types.Date{Time: time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)},
		Document: map[string]any{
			"buyer": map[string]any{
				"identification_type": "ruc",
				"identification":      "1790012345001",
				"name":                "CLIENTE FISCALBASE S.A.",
				"email":               "billing@customer.ec",
			},
			"lines": []map[string]any{{
				"description": "Implementation package",
				"quantity":    "1",
				"unit_price":  "250.00",
				"taxes":       []map[string]any{{"type": "iva", "rate": "iva_15"}},
			}},
			"payments": []map[string]any{{"method": "otros_sistema_financiero"}},
		},
	}, &fiscalbase.CommandOptions{IdempotencyKey: "quote-9001"})
	if err != nil {
		log.Fatal(err)
	}

	to := []string{"billing@customer.ec"}
	if _, err := client.Quotes.Send(ctx, quote.Data.ID, contract.SendQuote{
		To: &to,
	}, &fiscalbase.CommandOptions{IdempotencyKey: "quote-9001-send"}); err != nil {
		log.Fatal(err)
	}

	if _, err := client.Quotes.Accept(ctx, quote.Data.ID, &fiscalbase.CommandOptions{
		IdempotencyKey: "quote-9001-accept",
	}); err != nil {
		log.Fatal(err)
	}

	pdf, err := client.Quotes.PDF(ctx, quote.Data.ID)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Quote PDF bytes:", len(pdf.Data))

	invoice, err := client.Quotes.Convert(ctx, quote.Data.ID, contract.ConvertQuote{}, fiscalbase.ConvertOptions{
		IdempotencyKey: "quote-9001-convert",
	})
	if err != nil {
		log.Fatal(err)
	}
	if quoteID, err := invoice.Data.QuoteID.Get(); err == nil {
		fmt.Println("Invoice:", invoice.Data.Number, "from quote:", quoteID)
	}
}
```

## Document Retrieval, XML/PDF Downloads, and Resubmission

Unwrap `contract.Document` with `AsInvoice()`, download authorized XML and PDF bytes, handle HTTP `409 file_not_ready` by retrying the file download later, and fix `returned` invoices with `client.Invoices.Resubmit`.

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"

	fiscalbase "github.com/fiscalbase/sdk-go"
	"github.com/fiscalbase/sdk-go/contract"
)

func main() {
	client, err := fiscalbase.New(os.Getenv("FISCALBASE_API_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	docID := "0192f3a0-0001-7000-8000-000000000010"

	doc, err := client.Documents.Get(ctx, docID)
	if err != nil {
		log.Fatal(err)
	}
	inv, err := doc.Data.AsInvoice()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(inv.Number, inv.Status, inv.Total)

	xmlRes, err := client.Documents.XML(ctx, docID)
	if err != nil {
		var apiErr *fiscalbase.APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusConflict &&
			apiErr.Problem.Code != nil && *apiErr.Problem.Code == "file_not_ready" {
			log.Println("file not ready yet; retry download with the same document ID")
			return
		}
		log.Fatal(err)
	}
	pdfRes, err := client.Documents.PDF(ctx, docID)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("XML bytes:", len(xmlRes.Data), "PDF bytes:", len(pdfRes.Data))

	// Correct a returned invoice while keeping its number and access key:
	var fix fiscalbase.ResubmitInvoice
	if err := fix.Buyer.FromFinalConsumerBuyer(contract.FinalConsumerBuyer{
		IdentificationType: "consumidor_final",
	}); err != nil {
		log.Fatal(err)
	}
	var iva contract.InvoiceTaxInput
	if err := iva.FromInvoiceIVAInput(contract.InvoiceIVAInput{Type: "iva", Rate: "iva_15"}); err != nil {
		log.Fatal(err)
	}
	fix.Lines = []contract.InvoiceLineInput{{
		Description: "Ground coffee",
		Quantity:    "1",
		UnitPrice:   "3.50",
		Taxes:       []contract.InvoiceTaxInput{iva},
	}}
	fix.Payments = []contract.InvoicePaymentInput{{Method: "sin_sistema_financiero"}}

	resubmitted, err := client.Invoices.Resubmit(ctx, docID, fix, "order-5001-fix-1")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Resubmitted:", resubmitted.Data.ID, resubmitted.Data.Status)
}
```

## Pagination: Lazy Iterator and Manual Cursor Paging

`Documents.Iterate` snapshots filters and stops fetching immediately when you `break`. Use `Documents.List` with `NextCursor.Get()` when you store cursors across requests or jobs.

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	fiscalbase "github.com/fiscalbase/sdk-go"
	"github.com/fiscalbase/sdk-go/contract"
)

func main() {
	client, err := fiscalbase.New(os.Getenv("FISCALBASE_API_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()

	// Lazy iterator with early break:
	filters := fiscalbase.DocumentFilters{
		Status: []contract.EcListDocumentsParamsStatus{"authorized"},
		Type:   []contract.EcListDocumentsParamsType{"invoice"},
	}
	count := 0
	for doc, err := range client.Documents.Iterate(ctx, &filters) {
		if err != nil {
			log.Fatal(err)
		}
		inv, err := doc.AsInvoice()
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(inv.Number, inv.Total)
		count++
		if count >= 20 {
			break
		}
	}

	// Manual cursor paging:
	limit := 50
	pageFilters := fiscalbase.DocumentFilters{
		Limit:  &limit,
		Status: []contract.EcListDocumentsParamsStatus{"authorized"},
	}
	for {
		page, err := client.Documents.List(ctx, &pageFilters)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("Fetched page:", len(page.Data.Data))
		next, err := page.Data.NextCursor.Get()
		if err != nil || next == "" {
			break
		}
		pageFilters.Cursor = &next
	}
}
```

## Error Handling (`*fiscalbase.APIError` and Timeouts)

Branch on `Problem.Type`, `Problem.Code`, and `Problem.Errors` rather than `Problem.Title`. Check `context.DeadlineExceeded` with `errors.Is`.

```go
package main

import (
	"context"
	"errors"
	"log"
	"os"

	fiscalbase "github.com/fiscalbase/sdk-go"
)

func main() {
	client, err := fiscalbase.New(os.Getenv("FISCALBASE_API_KEY"))
	if err != nil {
		log.Fatal(err)
	}

	_, err = client.Taxpayers.Lookup(context.Background(), "0000000000000")
	if err == nil {
		return
	}

	if errors.Is(err, context.DeadlineExceeded) {
		log.Println("request timed out; retry idempotent writes with the original IdempotencyKey")
		return
	}

	var apiErr *fiscalbase.APIError
	if errors.As(err, &apiErr) {
		code := ""
		if apiErr.Problem.Code != nil {
			code = *apiErr.Problem.Code
		}
		log.Printf("HTTP %d type=%s code=%s request_id=%s",
			apiErr.StatusCode, apiErr.Problem.Type, code, apiErr.RequestID)
		if apiErr.Problem.Errors != nil {
			for _, entry := range *apiErr.Problem.Errors {
				log.Printf("  field=%s code=%s message=%s", entry.Path, entry.Code, entry.Message)
			}
		}
	}
}
```

## Webhook Verification (Standard Webhooks)

Read raw `r.Body` bytes unmodified and pass them to `fiscalbase.VerifyWebhook(body, r.Header, secret)`. No API key is needed. Check `event.Known` before unmarshaling `event.Data` into a typed `contract` struct, and deduplicate on `event.ID`.

```go
package main

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"

	fiscalbase "github.com/fiscalbase/sdk-go"
	"github.com/fiscalbase/sdk-go/contract"
)

func main() {
	secret := os.Getenv("FISCALBASE_WEBHOOK_SECRET")

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "failed to read body", http.StatusBadRequest)
			return
		}

		event, err := fiscalbase.VerifyWebhook(body, r.Header, secret)
		if err != nil {
			http.Error(w, "invalid webhook signature", http.StatusUnauthorized)
			return
		}

		if event.Known && event.Type == "invoice.authorized" {
			var invoice contract.Invoice
			if err := json.Unmarshal(event.Data, &invoice); err != nil {
				http.Error(w, "invalid invoice payload", http.StatusBadRequest)
				return
			}
			// Persist event.ID with invoice.ID to ignore duplicate deliveries.
			log.Printf("authorized invoice %s (event %s)", invoice.Number, event.ID)
		}

		w.WriteHeader(http.StatusNoContent)
	})

	log.Fatal(http.ListenAndServe(":8080", handler))
}
```

## Generated API Escape Hatch (`client.API`)

Access every public v1 operation on `client.API` (`*contract.ClientWithResponses`), including catalog endpoints, streaming multipart file imports with `types.File`, and live Server-Sent Events (`StreamEvents`). Always close `resp.Body` on non-`WithResponse` methods.

```go
package main

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"

	fiscalbase "github.com/fiscalbase/sdk-go"
	"github.com/fiscalbase/sdk-go/contract"
	"github.com/oapi-codegen/runtime/types"
)

func main() {
	client, err := fiscalbase.New(os.Getenv("FISCALBASE_API_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()

	// Typed generated operation:
	limit := 25
	products, err := client.API.EcListProductsWithResponse(ctx, &contract.EcListProductsParams{
		Limit: &limit,
	})
	if err != nil {
		log.Fatal(err)
	}
	if products.JSON200 != nil {
		fmt.Println("Products:", len(products.JSON200.Data))
	}

	// Streaming multipart import:
	var xmlFile types.File
	xmlFile.InitFromBytes([]byte("<factura/>"), "factura.xml")
	imp, err := client.API.EcCreateImportMultipartWithResponse(ctx, nil, contract.EcCreateImportMultipartRequestBody{
		File: []types.File{xmlFile},
	})
	if err != nil {
		log.Fatal(err)
	}
	if imp.JSON201 != nil {
		fmt.Println("Import ID:", imp.JSON201.ID)
	}

	// Live SSE stream:
	eventTypes := "invoice.authorized,invoice.returned"
	stream, err := client.API.StreamEvents(ctx, &contract.StreamEventsParams{
		Types: &eventTypes,
	})
	if err != nil {
		log.Fatal(err)
	}
	defer stream.Body.Close()

	scanner := bufio.NewScanner(stream.Body)
	for scanner.Scan() {
		fmt.Println(scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		log.Fatal(err)
	}
}
```
