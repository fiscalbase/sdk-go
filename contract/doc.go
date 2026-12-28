// Package contract defines the generated OpenAPI 3.1 models and typed HTTP
// client (*ClientWithResponses) for the public Fiscalbase v1 API.
//
// Most callers initialize a client via github.com/fiscalbase/sdk-go
// (fiscalbase.New) and import this package for request structs, response types,
// filter enums, and union helpers.
//
// # Union wrappers (From* and As*)
//
// OpenAPI oneOf schemas generate opaque union structs whose value is stored in
// raw JSON. Populate request unions with pointer-receiver From* methods before
// sending a request:
//
//   - InvoiceBuyer.FromFinalConsumerBuyer, InvoiceBuyer.FromRUCBuyer,
//     InvoiceBuyer.FromCedulaBuyer, InvoiceBuyer.FromPassportBuyer,
//     InvoiceBuyer.FromForeignBuyer
//   - InvoiceTaxInput.FromInvoiceIVAInput, InvoiceTaxInput.FromInvoiceICEInput,
//     InvoiceTaxInput.FromInvoiceIRBPNRInput
//   - CreateCreditNote_ModifiedDocument.FromDocumentReference
//   - CreateCreditNote_Lines.FromCreditedLine
//
// Decode response unions such as [Document] with value-receiver As* methods:
//
//   - Document.AsInvoice, Document.AsCreditNote, Document.AsDebitNote,
//     Document.AsWithholding, Document.AsDeliveryNote,
//     Document.AsPurchaseSettlement
//
// # Nullable fields, dates, and files
//
// Nullable response fields use nullable.Nullable[T] from
// github.com/oapi-codegen/nullable. Call Get() to check presence and nullness,
// GetOrEmpty() for zero-value fallback, or IsNull() to test explicit JSON null.
//
// Calendar date fields such as CreateQuote.ValidUntil use types.Date from
// github.com/oapi-codegen/runtime/types. Streaming multipart imports use
// types.File (initialized via InitFromBytes or InitFromMultipart) with
// (*ClientWithResponses).EcCreateImportMultipartWithResponse.
package contract
