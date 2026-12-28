// Package fiscalbase provides a typed, server-side Go client for the public
// Fiscalbase v1 API covering Ecuador SRI electronic invoicing across all six
// document families, RUC and cedula taxpayer lookup, quotes, XML and PDF
// downloads, cursor pagination, and Standard Webhooks verification.
//
// # Client and environments
//
// Construct a client with [New] and a server API key. The key prefix selects
// the host automatically:
//
//   - fb_sandbox_ routes to api-sandbox.fiscalbase.io (simulator, no tax validity)
//   - fb_test_ routes to api.fiscalbase.io (SRI testing environment)
//   - fb_live_ routes to api.fiscalbase.io (SRI production environment)
//
// A [Client] is safe to share across goroutines. Configure per-request
// deadlines, retry counts, and custom HTTP transports with [WithTimeout],
// [WithMaxRetries], and [WithTransport].
//
// # Services and escape hatch
//
// Resource services wrap the primary workflows and return [*Result] with
// decoded data, HTTP status, response headers, and request ID:
//
//   - [Client.Account] for key identity and business details
//   - [Client.Taxpayers] for Ecuador RUC and cedula lookup
//   - [Client.Invoices], [Client.CreditNotes], [Client.DebitNotes],
//     [Client.Withholdings], [Client.PurchaseSettlements], and
//     [Client.DeliveryNotes] for preview, issuance, and resubmission
//   - [Client.Quotes] for quote CRUD, email delivery, acceptance, PDF download,
//     and invoice conversion
//   - [Client.Documents] for retrieval, XML and PDF downloads, cursor paging,
//     and lazy iteration via [DocumentService.Iterate]
//   - [Client.API] (*contract.ClientWithResponses) for every public v1
//     operation, streaming Server-Sent Events, and multipart imports
//
// # Contract unions, nullables, errors, and webhooks
//
// Request and response types live in github.com/fiscalbase/sdk-go/contract.
// Populate OpenAPI oneOf fields with From* methods (such as
// FromFinalConsumerBuyer, FromRUCBuyer, FromInvoiceIVAInput,
// FromDocumentReference, and FromCreditedLine) and unwrap document unions with
// As* methods (such as Document.AsInvoice). Read nullable fields with
// nullable.Nullable[T].Get().
//
// Inspect HTTP and protocol failures with errors.As against [*APIError],
// checking StatusCode, RequestID, Problem.Type, Problem.Code, and
// Problem.Errors. Verify webhook deliveries on raw r.Body bytes with
// [VerifyWebhook], which does not require an API key.
package fiscalbase
