package fiscalbase_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"time"

	fiscalbase "github.com/fiscalbase/sdk-go"
	"github.com/fiscalbase/sdk-go/contract"
	"github.com/oapi-codegen/runtime/types"
)

type exampleRoundTripper func(*http.Request) (*http.Response, error)

func (f exampleRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func exampleJSONResponse(status int, body string, headers ...[2]string) *http.Response {
	h := http.Header{"Content-Type": []string{"application/json"}}
	for _, pair := range headers {
		h.Set(pair[0], pair[1])
	}
	return &http.Response{
		StatusCode: status,
		Header:     h,
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func ExampleNew() {
	transport := exampleRoundTripper(func(r *http.Request) (*http.Response, error) {
		return exampleJSONResponse(200, `{"business":{"legal_name":"MI EMPRESA S.A.","ruc":"1790012345001"},"environment":"sandbox"}`, [2]string{"X-Request-ID", "req_1"}), nil
	})

	client, err := fiscalbase.New(
		"fb_sandbox_example",
		fiscalbase.WithTimeout(10*time.Second),
		fiscalbase.WithMaxRetries(0),
		fiscalbase.WithTransport(transport),
	)
	if err != nil {
		panic(err)
	}

	me, err := client.Account.Me(context.Background())
	if err != nil {
		panic(err)
	}
	fmt.Println(me.Data.Business.LegalName, me.Data.Environment, me.RequestID)
	// Output:
	// MI EMPRESA S.A. sandbox req_1
}

func ExampleTaxpayerService_Lookup() {
	transport := exampleRoundTripper(func(r *http.Request) (*http.Response, error) {
		return exampleJSONResponse(200, `{"name":"CLIENTE FISCALBASE S.A.","stale":false,"registration":{"status":"ACTIVO","type":"SOCIEDAD"}}`), nil
	})

	client, err := fiscalbase.New("fb_sandbox_example", fiscalbase.WithTransport(transport))
	if err != nil {
		panic(err)
	}

	found, err := client.Taxpayers.Lookup(context.Background(), "1790012345001")
	if err != nil {
		panic(err)
	}
	reg, err := found.Data.Registration.Get()
	if err != nil {
		panic(err)
	}
	fmt.Println(found.Data.Name, reg.Status)
	// Output:
	// CLIENTE FISCALBASE S.A. ACTIVO
}

func ExampleInvoiceService_Create() {
	transport := exampleRoundTripper(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/v1/ec/invoices/preview":
			return exampleJSONResponse(200, `{"preview_id":"prev_1","total":"1.15"}`), nil
		case "/v1/ec/invoices":
			return exampleJSONResponse(201, `{"id":"inv_1","number":"001-001-000000001","status":"pending","total":"1.15"}`), nil
		default:
			return exampleJSONResponse(404, `{"type":"not_found","title":"Not found","status":404}`), nil
		}
	})

	client, err := fiscalbase.New("fb_sandbox_example", fiscalbase.WithTransport(transport))
	if err != nil {
		panic(err)
	}

	var req fiscalbase.CreateInvoice
	if err := req.Buyer.FromFinalConsumerBuyer(contract.FinalConsumerBuyer{
		IdentificationType: "consumidor_final",
	}); err != nil {
		panic(err)
	}
	var iva contract.InvoiceTaxInput
	if err := iva.FromInvoiceIVAInput(contract.InvoiceIVAInput{Type: "iva", Rate: "iva_15"}); err != nil {
		panic(err)
	}
	req.Lines = []contract.InvoiceLineInput{{
		Description: "Café",
		Quantity:    "1",
		UnitPrice:   "1.00",
		Taxes:       []contract.InvoiceTaxInput{iva},
	}}
	req.Payments = []contract.InvoicePaymentInput{{Method: "sin_sistema_financiero"}}

	ctx := context.Background()
	preview, err := client.Invoices.Preview(ctx, req, nil)
	if err != nil {
		panic(err)
	}
	invoice, err := client.Invoices.Create(ctx, req, fiscalbase.IssueOptions{
		IdempotencyKey: "order-1041",
		PreviewID:      &preview.Data.PreviewID,
	})
	if err != nil {
		panic(err)
	}
	fmt.Println(invoice.Data.ID, invoice.Data.Number, invoice.Data.Status)
	// Output:
	// inv_1 001-001-000000001 pending
}

func ExampleInvoiceService_Create_rucBuyer() {
	transport := exampleRoundTripper(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/v1/ec/invoices/preview":
			return exampleJSONResponse(200, `{"preview_id":"prev_2","total":"276.00"}`), nil
		case "/v1/ec/invoices":
			return exampleJSONResponse(201, `{"id":"inv_2","number":"001-002-000000001","status":"pending","total":"276.00"}`), nil
		default:
			return exampleJSONResponse(404, `{"type":"not_found","title":"Not found","status":404}`), nil
		}
	})

	client, err := fiscalbase.New("fb_sandbox_example", fiscalbase.WithTransport(transport))
	if err != nil {
		panic(err)
	}

	email := "compras@cliente.ec"
	code := "SKU-1"
	emissionPoint := "001-002"

	var req fiscalbase.CreateInvoice
	if err := req.Buyer.FromRUCBuyer(contract.RUCBuyer{
		IdentificationType: "ruc",
		Identification:     "1790012345001",
		Name:               "CLIENTE FISCALBASE S.A.",
		Email:              &email,
	}); err != nil {
		panic(err)
	}
	var iva contract.InvoiceTaxInput
	if err := iva.FromInvoiceIVAInput(contract.InvoiceIVAInput{Type: "iva", Rate: "iva_15"}); err != nil {
		panic(err)
	}
	req.Lines = []contract.InvoiceLineInput{{
		Code:        &code,
		Description: "Taladro percutor",
		Quantity:    "2",
		UnitPrice:   "120.00",
		Taxes:       []contract.InvoiceTaxInput{iva},
	}}
	req.Payments = []contract.InvoicePaymentInput{{Method: "otros_sistema_financiero"}}

	ctx := context.Background()
	preview, err := client.Invoices.Preview(ctx, req, &fiscalbase.PreviewOptions{EmissionPoint: &emissionPoint})
	if err != nil {
		panic(err)
	}
	invoice, err := client.Invoices.Create(ctx, req, fiscalbase.IssueOptions{
		IdempotencyKey: "order-1042",
		PreviewID:      &preview.Data.PreviewID,
		EmissionPoint:  &emissionPoint,
	})
	if err != nil {
		panic(err)
	}
	fmt.Println(invoice.Data.Number, invoice.Data.Total)
	// Output:
	// 001-002-000000001 276.00
}

func ExampleInvoiceService_Resubmit() {
	transport := exampleRoundTripper(func(r *http.Request) (*http.Response, error) {
		return exampleJSONResponse(200, `{"id":"inv_1","number":"001-001-000000001","status":"pending"}`), nil
	})

	client, err := fiscalbase.New("fb_sandbox_example", fiscalbase.WithTransport(transport))
	if err != nil {
		panic(err)
	}

	var fix fiscalbase.ResubmitInvoice
	if err := fix.Buyer.FromFinalConsumerBuyer(contract.FinalConsumerBuyer{
		IdentificationType: "consumidor_final",
	}); err != nil {
		panic(err)
	}
	var iva contract.InvoiceTaxInput
	if err := iva.FromInvoiceIVAInput(contract.InvoiceIVAInput{Type: "iva", Rate: "iva_15"}); err != nil {
		panic(err)
	}
	fix.Lines = []contract.InvoiceLineInput{{
		Description: "Café molido",
		Quantity:    "1",
		UnitPrice:   "1.00",
		Taxes:       []contract.InvoiceTaxInput{iva},
	}}
	fix.Payments = []contract.InvoicePaymentInput{{Method: "sin_sistema_financiero"}}

	resubmitted, err := client.Invoices.Resubmit(context.Background(), "inv_1", fix, "order-1041-fix-1")
	if err != nil {
		panic(err)
	}
	fmt.Println(resubmitted.Data.ID, resubmitted.Data.Status)
	// Output:
	// inv_1 pending
}

func ExampleCreditNoteService_Create() {
	transport := exampleRoundTripper(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/v1/ec/credit-notes/preview":
			return exampleJSONResponse(200, `{"preview_id":"prev_nc_1","total":"138.00"}`), nil
		case "/v1/ec/credit-notes":
			return exampleJSONResponse(201, `{"id":"nc_1","number":"001-001-000000001","total":"138.00"}`), nil
		default:
			return exampleJSONResponse(404, `{"type":"not_found","title":"Not found","status":404}`), nil
		}
	})

	client, err := fiscalbase.New("fb_sandbox_example", fiscalbase.WithTransport(transport))
	if err != nil {
		panic(err)
	}

	var req fiscalbase.CreateCreditNote
	req.Reason = "Devolución de 1 unidad"
	if err := req.ModifiedDocument.FromDocumentReference(contract.DocumentReference{
		DocumentID: "inv_2",
	}); err != nil {
		panic(err)
	}
	var line contract.CreateCreditNote_Lines
	if err := line.FromCreditedLine(contract.CreditedLine{
		Code:     "SKU-1",
		Quantity: "1",
	}); err != nil {
		panic(err)
	}
	req.Lines = []contract.CreateCreditNote_Lines{line}

	ctx := context.Background()
	preview, err := client.CreditNotes.Preview(ctx, req, nil)
	if err != nil {
		panic(err)
	}
	cn, err := client.CreditNotes.Create(ctx, req, fiscalbase.IssueOptions{
		IdempotencyKey: "cn-1042-1",
		PreviewID:      &preview.Data.PreviewID,
	})
	if err != nil {
		panic(err)
	}
	fmt.Println(cn.Data.ID, cn.Data.Number, cn.Data.Total)
	// Output:
	// nc_1 001-001-000000001 138.00
}

func ExampleQuoteService_Convert() {
	transport := exampleRoundTripper(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/v1/ec/quotes":
			return exampleJSONResponse(201, `{"id":"qt_1","number":"PRO-000001","status":"draft"}`), nil
		case "/v1/ec/quotes/qt_1/send":
			return exampleJSONResponse(200, `{"id":"qt_1","status":"sent"}`), nil
		case "/v1/ec/quotes/qt_1/accept":
			return exampleJSONResponse(200, `{"id":"qt_1","status":"accepted"}`), nil
		case "/v1/ec/quotes/qt_1/pdf":
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/pdf"}}, Body: io.NopCloser(strings.NewReader("%PDF-1.7"))}, nil
		case "/v1/ec/quotes/qt_1/convert":
			return exampleJSONResponse(201, `{"id":"inv_9","number":"001-001-000000009","quote_id":"qt_1"}`), nil
		default:
			return exampleJSONResponse(404, `{"type":"not_found","title":"Not found","status":404}`), nil
		}
	})

	client, err := fiscalbase.New("fb_sandbox_example", fiscalbase.WithTransport(transport))
	if err != nil {
		panic(err)
	}
	ctx := context.Background()

	quote, err := client.Quotes.Create(ctx, contract.CreateQuote{
		ValidUntil: types.Date{Time: time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)},
		Document:   map[string]any{},
	}, &fiscalbase.CommandOptions{IdempotencyKey: "quote-1"})
	if err != nil {
		panic(err)
	}
	to := []string{"compras@cliente.ec"}
	if _, err := client.Quotes.Send(ctx, quote.Data.ID, contract.SendQuote{To: &to}, &fiscalbase.CommandOptions{IdempotencyKey: "quote-1-send"}); err != nil {
		panic(err)
	}
	if _, err := client.Quotes.Accept(ctx, quote.Data.ID, &fiscalbase.CommandOptions{IdempotencyKey: "quote-1-accept"}); err != nil {
		panic(err)
	}
	pdf, err := client.Quotes.PDF(ctx, quote.Data.ID)
	if err != nil {
		panic(err)
	}
	invoice, err := client.Quotes.Convert(ctx, quote.Data.ID, contract.ConvertQuote{}, fiscalbase.ConvertOptions{
		IdempotencyKey: "quote-1-convert",
	})
	if err != nil {
		panic(err)
	}
	quoteID, err := invoice.Data.QuoteID.Get()
	if err != nil {
		panic(err)
	}
	fmt.Println(invoice.Data.Number, quoteID, len(pdf.Data))
	// Output:
	// 001-001-000000009 qt_1 8
}

func ExampleDocumentService_Get() {
	xmlAttempts := 0
	transport := exampleRoundTripper(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/v1/ec/documents/inv_1":
			return exampleJSONResponse(200, `{"id":"inv_1","type":"invoice","number":"001-001-000000001","status":"authorized","total":"1.15"}`), nil
		case "/v1/ec/documents/inv_1/xml":
			xmlAttempts++
			if xmlAttempts == 1 {
				return exampleJSONResponse(409, `{"type":"conflict","code":"file_not_ready","title":"File not ready","status":409}`), nil
			}
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("<factura/>"))}, nil
		case "/v1/ec/documents/inv_1/pdf":
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("%PDF-1.7"))}, nil
		default:
			return exampleJSONResponse(404, `{"type":"not_found","title":"Not found","status":404}`), nil
		}
	})

	client, err := fiscalbase.New("fb_sandbox_example", fiscalbase.WithTransport(transport))
	if err != nil {
		panic(err)
	}
	ctx := context.Background()

	doc, err := client.Documents.Get(ctx, "inv_1")
	if err != nil {
		panic(err)
	}
	inv, err := doc.Data.AsInvoice()
	if err != nil {
		panic(err)
	}

	_, err = client.Documents.XML(ctx, inv.ID)
	var apiErr *fiscalbase.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusConflict &&
		apiErr.Problem.Code != nil && *apiErr.Problem.Code == "file_not_ready" {
		xmlRes, err := client.Documents.XML(ctx, inv.ID)
		if err != nil {
			panic(err)
		}
		pdfRes, err := client.Documents.PDF(ctx, inv.ID)
		if err != nil {
			panic(err)
		}
		fmt.Println(inv.Number, string(xmlRes.Data), len(pdfRes.Data))
	}
	// Output:
	// 001-001-000000001 <factura/> 8
}

func ExampleDocumentService_Iterate() {
	transport := exampleRoundTripper(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("cursor") == "" {
			return exampleJSONResponse(200, `{"data":[{"id":"inv_1","number":"001-001-000000001","total":"10.00"}],"next_cursor":"page_2"}`), nil
		}
		return exampleJSONResponse(200, `{"data":[{"id":"inv_2","number":"001-001-000000002","total":"20.00"}],"next_cursor":null}`), nil
	})

	client, err := fiscalbase.New("fb_sandbox_example", fiscalbase.WithTransport(transport))
	if err != nil {
		panic(err)
	}
	ctx := context.Background()

	filters := fiscalbase.DocumentFilters{
		Status: []contract.EcListDocumentsParamsStatus{"authorized"},
		Type:   []contract.EcListDocumentsParamsType{"invoice"},
	}
	for doc, err := range client.Documents.Iterate(ctx, &filters) {
		if err != nil {
			panic(err)
		}
		inv, err := doc.AsInvoice()
		if err != nil {
			panic(err)
		}
		fmt.Println(inv.Number, inv.Total)
	}

	// Manual cursor paging with Documents.List:
	page, err := client.Documents.List(ctx, &filters)
	if err != nil {
		panic(err)
	}
	next, err := page.Data.NextCursor.Get()
	if err != nil {
		panic(err)
	}
	fmt.Println("next_cursor:", next)
	// Output:
	// 001-001-000000001 10.00
	// 001-001-000000002 20.00
	// next_cursor: page_2
}

func ExampleAPIError() {
	transport := exampleRoundTripper(func(r *http.Request) (*http.Response, error) {
		return exampleJSONResponse(
			422,
			`{"type":"validation_error","code":"invalid_request","title":"Validation failed","status":422,"errors":[{"path":"lines.0.quantity","code":"too_small","message":"must be positive"}]}`,
			[2]string{"X-Request-ID", "req_422"},
		), nil
	})

	client, err := fiscalbase.New("fb_sandbox_example", fiscalbase.WithTransport(transport), fiscalbase.WithMaxRetries(0))
	if err != nil {
		panic(err)
	}

	_, err = client.Taxpayers.Lookup(context.Background(), "invalid")
	var apiErr *fiscalbase.APIError
	if errors.As(err, &apiErr) {
		fmt.Println(apiErr.StatusCode, apiErr.RequestID, apiErr.Problem.Type, *apiErr.Problem.Code)
		if apiErr.Problem.Errors != nil {
			for _, field := range *apiErr.Problem.Errors {
				fmt.Println(field.Path, field.Code)
			}
		}
	}
	// Output:
	// 422 req_422 validation_error invalid_request
	// lines.0.quantity too_small
}

func ExampleVerifyWebhook() {
	rawKey := []byte("example-webhook-secret")
	secret := "whsec_" + base64.StdEncoding.EncodeToString(rawKey)
	payload := []byte(`{"id":"evt_1","api_version":"1","type":"invoice.authorized","timestamp":"2026-01-01T00:00:00Z","data":{"id":"inv_1","number":"001-001-000000001","total":"1.15"}}`)
	ts := strconv.FormatInt(time.Now().Unix(), 10)

	mac := hmac.New(sha256.New, rawKey)
	fmt.Fprintf(mac, "evt_1.%s.", ts)
	mac.Write(payload)
	sig := "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "bad body", http.StatusBadRequest)
			return
		}
		event, err := fiscalbase.VerifyWebhook(body, r.Header, secret)
		if err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if event.Known && event.Type == "invoice.authorized" {
			var invoice contract.Invoice
			if err := json.Unmarshal(event.Data, &invoice); err != nil {
				http.Error(w, "bad payload", http.StatusBadRequest)
				return
			}
			fmt.Println(event.ID, invoice.Number, invoice.Total)
		}
		w.WriteHeader(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodPost, "/webhooks/fiscalbase", bytes.NewReader(payload))
	req.Header.Set("Webhook-Id", "evt_1")
	req.Header.Set("Webhook-Timestamp", ts)
	req.Header.Set("Webhook-Signature", sig)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	fmt.Println("status:", rec.Code)
	// Output:
	// evt_1 001-001-000000001 1.15
	// status: 204
}

func ExampleClient_escapeHatch() {
	transport := exampleRoundTripper(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/v1/ec/products":
			return exampleJSONResponse(200, `{"data":[{"id":"prod_1","description":"Café"}]}`), nil
		case "/v1/ec/imports":
			_, _ = io.ReadAll(r.Body)
			return exampleJSONResponse(201, `{"id":"imp_1"}`), nil
		case "/v1/events":
			return &http.Response{
				StatusCode: 200,
				Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
				Body:       io.NopCloser(strings.NewReader("event: invoice.authorized\n")),
			}, nil
		default:
			return exampleJSONResponse(404, `{"type":"not_found","title":"Not found","status":404}`), nil
		}
	})

	client, err := fiscalbase.New("fb_sandbox_example", fiscalbase.WithTransport(transport))
	if err != nil {
		panic(err)
	}
	ctx := context.Background()

	products, err := client.API.EcListProductsWithResponse(ctx, nil)
	if err != nil {
		panic(err)
	}
	fmt.Println("products:", len(products.JSON200.Data))

	var file types.File
	file.InitFromBytes([]byte("<factura/>"), "factura.xml")
	imp, err := client.API.EcCreateImportMultipartWithResponse(ctx, nil, contract.EcCreateImportMultipartRequestBody{
		File: []types.File{file},
	})
	if err != nil {
		panic(err)
	}
	fmt.Println("import:", imp.JSON201.ID)

	typesFilter := "invoice.authorized"
	stream, err := client.API.StreamEvents(ctx, &contract.StreamEventsParams{Types: &typesFilter})
	if err != nil {
		panic(err)
	}
	defer stream.Body.Close()

	scanner := bufio.NewScanner(stream.Body)
	if scanner.Scan() {
		fmt.Println(scanner.Text())
	}
	// Output:
	// products: 1
	// import: imp_1
	// event: invoice.authorized
}
