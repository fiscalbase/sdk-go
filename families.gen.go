// Code generated from spec/openapi.json; DO NOT EDIT.
package fiscalbase

import (
	"context"
	"github.com/fiscalbase/sdk-go/contract"
)

type CreateInvoice = contract.CreateInvoice
type ResubmitInvoice = contract.ResubmitInvoice
type InvoiceService struct{ api contract.ClientInterface }

// Preview calculates the document without issuing it.
func (s InvoiceService) Preview(ctx context.Context, body CreateInvoice, opts *PreviewOptions) (*Result[contract.InvoicePreview], error) {
	var p contract.EcPreviewInvoiceParams
	if opts != nil {
		p.FiscalbaseEmissionPoint = opts.EmissionPoint
	}
	return readJSON[contract.InvoicePreview](s.api.EcPreviewInvoice(ctx, &p, body))
}

// Create issues the document with the stable key saved for this order.
func (s InvoiceService) Create(ctx context.Context, body CreateInvoice, opts IssueOptions) (*Result[contract.Invoice], error) {
	p := contract.EcCreateInvoiceParams{IdempotencyKey: opts.IdempotencyKey, PreviewID: opts.PreviewID, FiscalbaseDraft: opts.Draft, FiscalbaseCashShift: opts.CashShift, FiscalbaseEmissionPoint: opts.EmissionPoint}
	return readJSON[contract.Invoice](s.api.EcCreateInvoice(ctx, &p, body))
}

// Resubmit sends a correction to a returned document.
func (s InvoiceService) Resubmit(ctx context.Context, id string, body ResubmitInvoice, key string) (*Result[contract.Invoice], error) {
	return readJSON[contract.Invoice](s.api.EcResubmitInvoice(ctx, id, &contract.EcResubmitInvoiceParams{IdempotencyKey: key}, body))
}

type CreateCreditNote = contract.CreateCreditNote
type ResubmitCreditNote = contract.ResubmitCreditNote
type CreditNoteService struct{ api contract.ClientInterface }

// Preview calculates the document without issuing it.
func (s CreditNoteService) Preview(ctx context.Context, body CreateCreditNote, opts *PreviewOptions) (*Result[contract.CreditNotePreview], error) {
	var p contract.EcPreviewCreditNoteParams
	if opts != nil {
		p.FiscalbaseEmissionPoint = opts.EmissionPoint
	}
	return readJSON[contract.CreditNotePreview](s.api.EcPreviewCreditNote(ctx, &p, body))
}

// Create issues the document with the stable key saved for this order.
func (s CreditNoteService) Create(ctx context.Context, body CreateCreditNote, opts IssueOptions) (*Result[contract.CreditNote], error) {
	p := contract.EcCreateCreditNoteParams{IdempotencyKey: opts.IdempotencyKey, PreviewID: opts.PreviewID, FiscalbaseDraft: opts.Draft, FiscalbaseCashShift: opts.CashShift, FiscalbaseEmissionPoint: opts.EmissionPoint}
	return readJSON[contract.CreditNote](s.api.EcCreateCreditNote(ctx, &p, body))
}

// Resubmit sends a correction to a returned document.
func (s CreditNoteService) Resubmit(ctx context.Context, id string, body ResubmitCreditNote, key string) (*Result[contract.CreditNote], error) {
	return readJSON[contract.CreditNote](s.api.EcResubmitCreditNote(ctx, id, &contract.EcResubmitCreditNoteParams{IdempotencyKey: key}, body))
}

type CreateDebitNote = contract.CreateDebitNote
type ResubmitDebitNote = contract.ResubmitDebitNote
type DebitNoteService struct{ api contract.ClientInterface }

// Preview calculates the document without issuing it.
func (s DebitNoteService) Preview(ctx context.Context, body CreateDebitNote, opts *PreviewOptions) (*Result[contract.DebitNotePreview], error) {
	var p contract.EcPreviewDebitNoteParams
	if opts != nil {
		p.FiscalbaseEmissionPoint = opts.EmissionPoint
	}
	return readJSON[contract.DebitNotePreview](s.api.EcPreviewDebitNote(ctx, &p, body))
}

// Create issues the document with the stable key saved for this order.
func (s DebitNoteService) Create(ctx context.Context, body CreateDebitNote, opts IssueOptions) (*Result[contract.DebitNote], error) {
	p := contract.EcCreateDebitNoteParams{IdempotencyKey: opts.IdempotencyKey, PreviewID: opts.PreviewID, FiscalbaseDraft: opts.Draft, FiscalbaseCashShift: opts.CashShift, FiscalbaseEmissionPoint: opts.EmissionPoint}
	return readJSON[contract.DebitNote](s.api.EcCreateDebitNote(ctx, &p, body))
}

// Resubmit sends a correction to a returned document.
func (s DebitNoteService) Resubmit(ctx context.Context, id string, body ResubmitDebitNote, key string) (*Result[contract.DebitNote], error) {
	return readJSON[contract.DebitNote](s.api.EcResubmitDebitNote(ctx, id, &contract.EcResubmitDebitNoteParams{IdempotencyKey: key}, body))
}

type CreateWithholding = contract.CreateWithholding
type ResubmitWithholding = contract.ResubmitWithholding
type WithholdingService struct{ api contract.ClientInterface }

// Preview calculates the document without issuing it.
func (s WithholdingService) Preview(ctx context.Context, body CreateWithholding, opts *PreviewOptions) (*Result[contract.WithholdingPreview], error) {
	var p contract.EcPreviewWithholdingParams
	if opts != nil {
		p.FiscalbaseEmissionPoint = opts.EmissionPoint
	}
	return readJSON[contract.WithholdingPreview](s.api.EcPreviewWithholding(ctx, &p, body))
}

// Create issues the document with the stable key saved for this order.
func (s WithholdingService) Create(ctx context.Context, body CreateWithholding, opts IssueOptions) (*Result[contract.Withholding], error) {
	p := contract.EcCreateWithholdingParams{IdempotencyKey: opts.IdempotencyKey, PreviewID: opts.PreviewID, FiscalbaseDraft: opts.Draft, FiscalbaseCashShift: opts.CashShift, FiscalbaseEmissionPoint: opts.EmissionPoint}
	return readJSON[contract.Withholding](s.api.EcCreateWithholding(ctx, &p, body))
}

// Resubmit sends a correction to a returned document.
func (s WithholdingService) Resubmit(ctx context.Context, id string, body ResubmitWithholding, key string) (*Result[contract.Withholding], error) {
	return readJSON[contract.Withholding](s.api.EcResubmitWithholding(ctx, id, &contract.EcResubmitWithholdingParams{IdempotencyKey: key}, body))
}

type CreateDeliveryNote = contract.CreateDeliveryNote
type ResubmitDeliveryNote = contract.ResubmitDeliveryNote
type DeliveryNoteService struct{ api contract.ClientInterface }

// Preview calculates the document without issuing it.
func (s DeliveryNoteService) Preview(ctx context.Context, body CreateDeliveryNote, opts *PreviewOptions) (*Result[contract.DeliveryNotePreview], error) {
	var p contract.EcPreviewDeliveryNoteParams
	if opts != nil {
		p.FiscalbaseEmissionPoint = opts.EmissionPoint
	}
	return readJSON[contract.DeliveryNotePreview](s.api.EcPreviewDeliveryNote(ctx, &p, body))
}

// Create issues the document with the stable key saved for this order.
func (s DeliveryNoteService) Create(ctx context.Context, body CreateDeliveryNote, opts IssueOptions) (*Result[contract.DeliveryNote], error) {
	p := contract.EcCreateDeliveryNoteParams{IdempotencyKey: opts.IdempotencyKey, PreviewID: opts.PreviewID, FiscalbaseDraft: opts.Draft, FiscalbaseCashShift: opts.CashShift, FiscalbaseEmissionPoint: opts.EmissionPoint}
	return readJSON[contract.DeliveryNote](s.api.EcCreateDeliveryNote(ctx, &p, body))
}

// Resubmit sends a correction to a returned document.
func (s DeliveryNoteService) Resubmit(ctx context.Context, id string, body ResubmitDeliveryNote, key string) (*Result[contract.DeliveryNote], error) {
	return readJSON[contract.DeliveryNote](s.api.EcResubmitDeliveryNote(ctx, id, &contract.EcResubmitDeliveryNoteParams{IdempotencyKey: key}, body))
}

type CreatePurchaseSettlement = contract.CreatePurchaseSettlement
type ResubmitPurchaseSettlement = contract.ResubmitPurchaseSettlement
type PurchaseSettlementService struct{ api contract.ClientInterface }

// Preview calculates the document without issuing it.
func (s PurchaseSettlementService) Preview(ctx context.Context, body CreatePurchaseSettlement, opts *PreviewOptions) (*Result[contract.PurchaseSettlementPreview], error) {
	var p contract.EcPreviewPurchaseSettlementParams
	if opts != nil {
		p.FiscalbaseEmissionPoint = opts.EmissionPoint
	}
	return readJSON[contract.PurchaseSettlementPreview](s.api.EcPreviewPurchaseSettlement(ctx, &p, body))
}

// Create issues the document with the stable key saved for this order.
func (s PurchaseSettlementService) Create(ctx context.Context, body CreatePurchaseSettlement, opts IssueOptions) (*Result[contract.PurchaseSettlement], error) {
	p := contract.EcCreatePurchaseSettlementParams{IdempotencyKey: opts.IdempotencyKey, PreviewID: opts.PreviewID, FiscalbaseDraft: opts.Draft, FiscalbaseCashShift: opts.CashShift, FiscalbaseEmissionPoint: opts.EmissionPoint}
	return readJSON[contract.PurchaseSettlement](s.api.EcCreatePurchaseSettlement(ctx, &p, body))
}

// Resubmit sends a correction to a returned document.
func (s PurchaseSettlementService) Resubmit(ctx context.Context, id string, body ResubmitPurchaseSettlement, key string) (*Result[contract.PurchaseSettlement], error) {
	return readJSON[contract.PurchaseSettlement](s.api.EcResubmitPurchaseSettlement(ctx, id, &contract.EcResubmitPurchaseSettlementParams{IdempotencyKey: key}, body))
}
