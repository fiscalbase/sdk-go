<p align="center">
  <a href="https://fiscalbase.io/api-facturacion-electronica-sri-ecuador?utm_source=sdk-go&amp;utm_medium=readme"><img src="https://assets.fiscalbase.io/packages/sdk-go/banner.svg" alt="Fiscalbase para Go: del pedido a la factura autorizada" width="100%"></a>
</p>

# Fiscalbase para Go

SDK oficial y tipado de Go para la API pública v1 de Fiscalbase (facturación electrónica SRI Ecuador). Consulta contribuyentes por RUC o cédula, calcula y emite los seis tipos de comprobantes, gestiona proformas, descarga XML y PDF autorizados, pagina resultados y verifica webhooks firmados desde tu servidor.

[Instalación](#instalación) | [Consultar RUC o cédula](#consulta-un-contribuyente-por-ruc-o-cédula) | [Facturas](#emite-una-factura-en-sandbox) | [Notas de crédito](#emite-una-nota-de-crédito) | [Proformas](#proformas-y-conversión-a-factura) | [Archivos y reenvío](#consulta-archivos-y-reenvío) | [Paginación](#paginación-de-comprobantes) | [Opciones y errores](#opciones-del-cliente-y-errores) | [Webhooks](#verifica-la-firma-del-webhook) | [API generada](#acceso-directo-a-la-api-generada) | [In English](#in-english) | [English Recipes](./docs/workflows.md)

## Instalación

Requiere Go 1.26.1 o posterior. Instala el módulo en tu aplicación de servidor:

```sh
go get github.com/fiscalbase/sdk-go
```

Guarda tu clave en `FISCALBASE_API_KEY` en el servidor y construye el cliente con `fiscalbase.New(key, opts...)`. El prefijo de la clave selecciona el servidor:

| Prefijo | Ambiente | Servidor |
| --- | --- | --- |
| `fb_sandbox_` | Simulador sin validez tributaria | `api-sandbox.fiscalbase.io` |
| `fb_test_` | Pruebas del SRI, con habilitación previa | `api.fiscalbase.io` |
| `fb_live_` | Producción | `api.fiscalbase.io` |

Los ejemplos siguientes usan [Sandbox](https://sandbox.fiscalbase.io/sign-up). El `*fiscalbase.Client` es seguro para uso concurrente entre goroutines.

## Consulta un contribuyente por RUC o cédula

Prueba con el RUC ficticio de Sandbox `1790012345001`. La consulta no crea un contacto ni emite un comprobante.

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	fiscalbase "github.com/fiscalbase/sdk-go"
)

func main() {
	key := os.Getenv("FISCALBASE_API_KEY")
	if !strings.HasPrefix(key, "fb_sandbox_") {
		log.Fatal("usa una clave fb_sandbox_")
	}
	client, err := fiscalbase.New(key)
	if err != nil {
		log.Fatal(err)
	}
	found, err := client.Taxpayers.Lookup(context.Background(), "1790012345001")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(found.Data.Name) // CLIENTE FISCALBASE S.A.
	if reg, err := found.Data.Registration.Get(); err == nil {
		fmt.Println(reg.Status) // ACTIVO
	}
}
```

Envía la identificación como cadena para conservar los ceros iniciales. Con un RUC, `Name` es la razón social. Con una cédula, es el nombre del titular y `Registration` puede ser `null` si no tiene RUC; usa `Registration.Get()` para leer campos `nullable.Nullable[T]`. Un `404` indica que no se encontró el contribuyente. Si `Stale` es `true`, el SRI no respondió y recibiste un dato guardado antes. [Campos de la respuesta](https://docs.fiscalbase.io/reference/catalog-and-contacts#consultar-un-ruc-o-una-cédula).

## Emite una factura en Sandbox

Importa `github.com/fiscalbase/sdk-go/contract` para los tipos de comprador, impuestos, líneas y pagos. Las uniones `oneOf` de OpenAPI se rellenan con helpers `From*` y las cantidades y precios van como cadenas decimales.

### Consumidor final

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

	var venta fiscalbase.CreateInvoice
	if err := venta.Buyer.FromFinalConsumerBuyer(contract.FinalConsumerBuyer{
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

	venta.Lines = []contract.InvoiceLineInput{{
		Description: "Café",
		Quantity:    "1",
		UnitPrice:   "1.00",
		Taxes:       []contract.InvoiceTaxInput{iva},
	}}
	venta.Payments = []contract.InvoicePaymentInput{{Method: "sin_sistema_financiero"}}

	ctx := context.Background()
	previa, err := client.Invoices.Preview(ctx, venta, nil)
	if err != nil {
		log.Fatal(err)
	}

	factura, err := client.Invoices.Create(ctx, venta, fiscalbase.IssueOptions{
		IdempotencyKey: "pedido-1041",
		PreviewID:      &previa.Data.PreviewID,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(factura.Data.ID, factura.Data.Number, factura.Data.Status)
}
```

### Comprador con RUC y punto de emisión

Usa `FromRUCBuyer` para facturar a un RUC y pasa `EmissionPoint` tanto en `PreviewOptions` como en `IssueOptions` cuando quieras seleccionar un punto de emisión distinto al predeterminado de la clave.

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

	email := "compras@cliente.ec"
	address := "Av. 10 de Agosto N21-44, Quito"
	code := "SKU-1"
	emissionPoint := "001-002"

	var venta fiscalbase.CreateInvoice
	if err := venta.Buyer.FromRUCBuyer(contract.RUCBuyer{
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

	venta.Lines = []contract.InvoiceLineInput{{
		Code:        &code,
		Description: "Taladro percutor",
		Quantity:    "2",
		UnitPrice:   "120.00",
		Taxes:       []contract.InvoiceTaxInput{iva},
	}}
	venta.Payments = []contract.InvoicePaymentInput{{Method: "otros_sistema_financiero"}}

	ctx := context.Background()
	previa, err := client.Invoices.Preview(ctx, venta, &fiscalbase.PreviewOptions{
		EmissionPoint: &emissionPoint,
	})
	if err != nil {
		log.Fatal(err)
	}

	factura, err := client.Invoices.Create(ctx, venta, fiscalbase.IssueOptions{
		IdempotencyKey: "pedido-1042",
		PreviewID:      &previa.Data.PreviewID,
		EmissionPoint:  &emissionPoint,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(factura.Data.ID, factura.Data.Number, factura.Data.Total)
}
```

La vista previa calcula totales e impuestos sin emitir ni consumir secuencial. La primera emisión responde `201`; `pending` indica que el SRI aún no autoriza el comprobante. Antes de emitir, guarda el cuerpo, la clave y las opciones, incluido el `PreviewID`. Si pierdes la respuesta, repite `Create` con esos mismos valores. Cancelar el contexto detiene la espera local y no anula el comprobante. Para otro pedido usa una clave nueva. [Idempotencia](https://docs.fiscalbase.io/reference/idempotency).

## Emite una nota de crédito

Cuando acreditas una factura autorizada dentro de Fiscalbase, referencia su `DocumentID` con `FromDocumentReference` y cada línea devuelta por su `Code` con `FromCreditedLine`. Una nota de crédito no devuelve dinero en la pasarela de pago.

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

	var nota fiscalbase.CreateCreditNote
	nota.Reason = "Devolución de 1 unidad por falla de fábrica"
	if err := nota.ModifiedDocument.FromDocumentReference(contract.DocumentReference{
		DocumentID: "0192f3a0-0001-7000-8000-000000000010",
	}); err != nil {
		log.Fatal(err)
	}

	var linea contract.CreateCreditNote_Lines
	if err := linea.FromCreditedLine(contract.CreditedLine{
		Code:     "SKU-1",
		Quantity: "1",
	}); err != nil {
		log.Fatal(err)
	}
	nota.Lines = []contract.CreateCreditNote_Lines{linea}

	ctx := context.Background()
	previa, err := client.CreditNotes.Preview(ctx, nota, nil)
	if err != nil {
		log.Fatal(err)
	}

	nc, err := client.CreditNotes.Create(ctx, nota, fiscalbase.IssueOptions{
		IdempotencyKey: "nc-pedido-1042-1",
		PreviewID:      &previa.Data.PreviewID,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(nc.Data.ID, nc.Data.Number, nc.Data.Total)
}
```

Los seis servicios de comprobantes (`Invoices`, `CreditNotes`, `DebitNotes`, `Withholdings`, `PurchaseSettlements` y `DeliveryNotes`) comparten la misma firma `Preview`, `Create` y `Resubmit`.

## Proformas y conversión a factura

Crear, enviar o aceptar una proforma no emite una factura. Cuando el cliente confirma, llama a `Quotes.Convert` con una clave de idempotencia dedicada en `ConvertOptions`; la factura resultante vincula la proforma en `QuoteID`.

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
				"email":               "compras@cliente.ec",
			},
			"lines": []map[string]any{{
				"description": "Consultoría técnica",
				"quantity":    "2",
				"unit_price":  "50.00",
				"taxes":       []map[string]any{{"type": "iva", "rate": "iva_15"}},
			}},
			"payments": []map[string]any{{"method": "otros_sistema_financiero"}},
		},
	}, &fiscalbase.CommandOptions{IdempotencyKey: "proforma-2001"})
	if err != nil {
		log.Fatal(err)
	}

	recipients := []string{"compras@cliente.ec"}
	if _, err := client.Quotes.Send(ctx, quote.Data.ID, contract.SendQuote{
		To: &recipients,
	}, &fiscalbase.CommandOptions{IdempotencyKey: "proforma-2001-send"}); err != nil {
		log.Fatal(err)
	}

	if _, err := client.Quotes.Accept(ctx, quote.Data.ID, &fiscalbase.CommandOptions{
		IdempotencyKey: "proforma-2001-accept",
	}); err != nil {
		log.Fatal(err)
	}

	pdf, err := client.Quotes.PDF(ctx, quote.Data.ID)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("PDF bytes:", len(pdf.Data))

	invoice, err := client.Quotes.Convert(ctx, quote.Data.ID, contract.ConvertQuote{}, fiscalbase.ConvertOptions{
		IdempotencyKey: "proforma-2001-convert",
	})
	if err != nil {
		log.Fatal(err)
	}
	if quoteID, err := invoice.Data.QuoteID.Get(); err == nil {
		fmt.Println("Factura:", invoice.Data.Number, "Proforma:", quoteID)
	}
}
```

## Consulta, archivos y reenvío

Tras emitir, espera el webhook firmado `invoice.authorized` antes de entregar XML o PDF al cliente. `Documents.XML` y `Documents.PDF` devuelven `[]byte`; si recibes `409` con código `file_not_ready`, vuelve a pedir el archivo con el mismo ID. Si el SRI devuelve un comprobante (`returned`), corrígelo con `Resubmit` usando una nueva clave de idempotencia.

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

	me, err := client.Account.Me(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(me.Data.Business.LegalName, me.Data.Environment)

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
			log.Println("XML aún en proceso; reintenta con el mismo docID")
			return
		}
		log.Fatal(err)
	}
	pdfRes, err := client.Documents.PDF(ctx, docID)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("XML:", len(xmlRes.Data), "PDF:", len(pdfRes.Data))

	// Si el documento quedó en estado returned, corrígelo conservando su número:
	var correccion fiscalbase.ResubmitInvoice
	if err := correccion.Buyer.FromFinalConsumerBuyer(contract.FinalConsumerBuyer{
		IdentificationType: "consumidor_final",
	}); err != nil {
		log.Fatal(err)
	}
	var iva contract.InvoiceTaxInput
	if err := iva.FromInvoiceIVAInput(contract.InvoiceIVAInput{Type: "iva", Rate: "iva_15"}); err != nil {
		log.Fatal(err)
	}
	correccion.Lines = []contract.InvoiceLineInput{{
		Description: "Café molido",
		Quantity:    "1",
		UnitPrice:   "1.00",
		Taxes:       []contract.InvoiceTaxInput{iva},
	}}
	correccion.Payments = []contract.InvoicePaymentInput{{Method: "sin_sistema_financiero"}}

	reenviada, err := client.Invoices.Resubmit(ctx, docID, correccion, "correccion-1041-v2")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Reenviada:", reenviada.Data.ID, reenviada.Data.Status)
}
```

## Paginación de comprobantes

`Documents.Iterate` hace una copia de los filtros y pide cada página bajo demanda; salir con `break` detiene las peticiones siguientes. Para control manual por cursor, usa `Documents.List` y lee `NextCursor.Get()`.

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

	filtros := fiscalbase.DocumentFilters{
		Status: []contract.EcListDocumentsParamsStatus{"authorized"},
		Type:   []contract.EcListDocumentsParamsType{"invoice"},
	}

	// Iteración perezosa con corte temprano:
	seen := 0
	for doc, err := range client.Documents.Iterate(ctx, &filtros) {
		if err != nil {
			log.Fatal(err)
		}
		factura, err := doc.AsInvoice()
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(factura.Number, factura.Total)
		seen++
		if seen >= 20 {
			break
		}
	}

	// Paginación manual por cursor:
	limit := 50
	pagina := fiscalbase.DocumentFilters{
		Limit:  &limit,
		Status: []contract.EcListDocumentsParamsStatus{"authorized"},
	}
	for {
		res, err := client.Documents.List(ctx, &pagina)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("Página con", len(res.Data.Data), "documentos")
		next, err := res.Data.NextCursor.Get()
		if err != nil || next == "" {
			break
		}
		pagina.Cursor = &next
	}
}
```

## Opciones del cliente y errores

El plazo predeterminado es de 30 segundos por operación, con hasta 2 reintentos automáticos en lecturas y en `POST` con cuerpo JSON reproducible y clave de idempotencia ante fallos de red, `429`, `500`, `502`, `503`, `504` o `409 idempotency_key_in_progress`. No se reintentan `idempotency_key_reused`, envíos sin clave ni cargas multipart. Si `Retry-After` supera el plazo restante, recibes el error HTTP original.

### Opciones del cliente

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
		fiscalbase.WithTimeout(10*time.Second),
		fiscalbase.WithMaxRetries(0),
		fiscalbase.WithTransport(transport),
	)
	if err != nil {
		log.Fatal(err)
	}

	me, err := client.Account.Me(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(me.Data.Business.RUC, me.RequestID)
}
```

### Inspección de `*fiscalbase.APIError` y plazos vencidos

Cada llamada devuelve `(*Result[T], error)` con `Data`, `StatusCode`, `Header` y `RequestID`. Ante cualquier error HTTP o un cuerpo de éxito vacío o inválido (`protocol_error`), inspecciona `*fiscalbase.APIError` con `errors.As`. Reconoce cancelaciones y timeouts con `errors.Is`.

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
		log.Println("tiempo de espera agotado; reintenta con la misma clave de idempotencia si era una emisión")
		return
	}

	var apiErr *fiscalbase.APIError
	if errors.As(err, &apiErr) {
		code := ""
		if apiErr.Problem.Code != nil {
			code = *apiErr.Problem.Code
		}
		log.Printf("HTTP %d type=%s code=%s request_id=%s title=%s",
			apiErr.StatusCode, apiErr.Problem.Type, code, apiErr.RequestID, apiErr.Problem.Title)
		if apiErr.Problem.Errors != nil {
			for _, fieldErr := range *apiErr.Problem.Errors {
				log.Printf("  %s: %s (%s)", fieldErr.Path, fieldErr.Code, fieldErr.Message)
			}
		}
	}
}
```

## Verifica la firma del webhook

Lee los bytes originales de `r.Body` antes de decodificar JSON y pásalos a `fiscalbase.VerifyWebhook` junto con `r.Header` y el secreto del endpoint (`whsec_...`). Esta verificación no requiere una API key. El helper valida la firma HMAC, la ventana temporal, el sobre y la coincidencia de `Webhook-Id`.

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
			http.Error(w, "invalid body", http.StatusBadRequest)
			return
		}

		evento, err := fiscalbase.VerifyWebhook(body, r.Header, secret)
		if err != nil {
			http.Error(w, "invalid signature", http.StatusUnauthorized)
			return
		}

		if evento.Known && evento.Type == "invoice.authorized" {
			var factura contract.Invoice
			if err := json.Unmarshal(evento.Data, &factura); err != nil {
				http.Error(w, "invalid payload", http.StatusBadRequest)
				return
			}
			// Guarda evento.ID junto con factura.ID para evitar duplicados.
			log.Printf("factura autorizada: %s (%s)", factura.Number, evento.ID)
		}

		w.WriteHeader(http.StatusNoContent)
	})

	log.Fatal(http.ListenAndServe(":8080", handler))
}
```

Un evento auténtico de una versión o tipo nuevo llega con `Known == false` y conserva su JSON original en `Data` y `Raw`. Responde `2xx` tras persistir el evento. [Webhooks](https://docs.fiscalbase.io/reference/webhooks).

## Acceso directo a la API generada

`client.API` expone `*contract.ClientWithResponses` con todas las operaciones públicas v1: métodos `*WithResponse` con respuestas tipadas, cargas multipart con `EcCreateImportMultipartWithResponse` y streaming Server-Sent Events con `StreamEvents`. En los métodos sin `WithResponse`, cierra `resp.Body` al terminar.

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

	// 1. Operación tipada generada fuera de los servicios de alto nivel:
	limit := 25
	products, err := client.API.EcListProductsWithResponse(ctx, &contract.EcListProductsParams{
		Limit: &limit,
	})
	if err != nil {
		log.Fatal(err)
	}
	if products.JSON200 != nil {
		fmt.Println("Productos:", len(products.JSON200.Data))
	}

	// 2. Importación multipart en streaming con types.File:
	var xmlFile types.File
	xmlFile.InitFromBytes([]byte("<factura/>"), "factura.xml")
	imp, err := client.API.EcCreateImportMultipartWithResponse(ctx, nil, contract.EcCreateImportMultipartRequestBody{
		File: []types.File{xmlFile},
	})
	if err != nil {
		log.Fatal(err)
	}
	if imp.JSON201 != nil {
		fmt.Println("Importación:", imp.JSON201.ID)
	}

	// 3. Flujo de eventos en vivo (SSE):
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

## Resumen de servicios

| Tarea | Método |
| --- | --- |
| Identidad de la clave, negocio y ambiente | `client.Account.Me` |
| Consultar RUC o cédula en el SRI | `client.Taxpayers.Lookup` |
| Vista previa, emisión y reenvío de los 6 comprobantes | `Preview`, `Create` y `Resubmit` en `Invoices`, `CreditNotes`, `DebitNotes`, `Withholdings`, `PurchaseSettlements` y `DeliveryNotes` |
| Obtener comprobante, XML y PDF | `client.Documents.Get`, `XML`, `PDF` |
| Listar y paginar comprobantes | `client.Documents.List`, `Iterate` |
| Proformas y conversión a factura | `client.Quotes.Create`, `List`, `Get`, `Update`, `Delete`, `Send`, `Accept`, `Convert`, `PDF` |
| Verificar firmas de webhooks | `fiscalbase.VerifyWebhook` |
| Cualquier operación v1, multipart o SSE | `client.API` (`*contract.ClientWithResponses`) |

## Desarrollo

`go test -race ./...` ejecuta toda la suite con transportes simulados sin credenciales. `go generate ./...` regenera los tipos y clientes con Python 3 y `oapi-codegen` desde `spec/openapi.json` ([especificación pública](https://api.fiscalbase.io/openapi.json)). [Licencia Apache 2.0](./LICENSE).

## In English

Fiscalbase Go SDK (`github.com/fiscalbase/sdk-go`, Go 1.26.1+) is the official typed server-side client for the Fiscalbase v1 Ecuador SRI electronic invoicing API. See [docs/workflows.md](./docs/workflows.md) for full English copy-pasteable Go recipes.

### Quick Reference

- **Install:** `go get github.com/fiscalbase/sdk-go`
- **Construct client:** `client, err := fiscalbase.New(os.Getenv("FISCALBASE_API_KEY"), opts...)`. Key prefixes select the host automatically: `fb_sandbox_` -> `api-sandbox.fiscalbase.io`, `fb_test_` and `fb_live_` -> `api.fiscalbase.io`.
- **Client options:** `fiscalbase.WithTimeout(d)`, `fiscalbase.WithMaxRetries(n)` (0 to 5, default 2), `fiscalbase.WithTransport(rt)`.
- **Taxpayer lookup:** `client.Taxpayers.Lookup(ctx, "1790012345001")` returns `Taxpayer`; read `found.Data.Registration.Get()` for SRI RUC status (`nullable.Nullable[T]`).
- **Invoices (preview, create, resubmit):** Build `fiscalbase.CreateInvoice` using `github.com/fiscalbase/sdk-go/contract` union helpers (`FromFinalConsumerBuyer`, `FromRUCBuyer`, `FromInvoiceIVAInput`) with decimal strings for quantities and unit prices. Call `client.Invoices.Preview(ctx, body, &fiscalbase.PreviewOptions{EmissionPoint: &ep})`, then `client.Invoices.Create(ctx, body, fiscalbase.IssueOptions{IdempotencyKey: key, PreviewID: &preview.Data.PreviewID, EmissionPoint: &ep})`. Fix returned documents with `client.Invoices.Resubmit(ctx, id, body, newKey)`.
- **Credit notes and other families:** `CreditNotes`, `DebitNotes`, `Withholdings`, `PurchaseSettlements`, and `DeliveryNotes` expose `Preview`, `Create`, and `Resubmit`. For credit notes referencing a Fiscalbase invoice, populate `ModifiedDocument.FromDocumentReference(contract.DocumentReference{DocumentID: id})` and `Lines[i].FromCreditedLine(contract.CreditedLine{Code: sku, Quantity: "1"})`.
- **Quotes and conversion:** `client.Quotes.Create`, `Send`, `Accept`, `PDF`, and `Convert(ctx, id, contract.ConvertQuote{}, fiscalbase.ConvertOptions{IdempotencyKey: key})`. Check `invoice.Data.QuoteID.Get()` on the issued invoice.
- **Documents and downloads:** `client.Account.Me(ctx)`, `client.Documents.Get(ctx, id)` with `doc.Data.AsInvoice()`, `client.Documents.XML(ctx, id)`, and `client.Documents.PDF(ctx, id)` (retry the same ID on HTTP `409` with `Problem.Code == "file_not_ready"`).
- **Pagination:** Lazy iteration with `client.Documents.Iterate(ctx, &fiscalbase.DocumentFilters{...})` (safe to `break` early) or manual cursor paging with `client.Documents.List(ctx, &filters)` and `page.Data.NextCursor.Get()`.
- **Errors:** Inspect `*fiscalbase.APIError` with `errors.As(err, &apiErr)` (`StatusCode`, `RequestID`, `Problem.Type`, `Problem.Code`, `Problem.Errors`), and timeouts with `errors.Is(err, context.DeadlineExceeded)`.
- **Webhooks:** Read raw `io.ReadAll(r.Body)` bytes in your `http.HandlerFunc`, verify with `fiscalbase.VerifyWebhook(body, r.Header, secret)` (no API key required), check `event.Known` and `event.Type`, then `json.Unmarshal(event.Data, &invoice)`.
- **Generated API escape hatch:** Use `client.API` (`*contract.ClientWithResponses`) for `EcListProductsWithResponse`, streaming multipart imports (`EcCreateImportMultipartWithResponse` with `types.File` + `InitFromBytes`), and live SSE (`client.API.StreamEvents`, closing `resp.Body`).
