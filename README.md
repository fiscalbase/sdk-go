<p align="center">
  <a href="https://fiscalbase.io/api-facturacion-electronica-sri-ecuador?utm_source=sdk-go&amp;utm_medium=readme"><img src="https://assets.fiscalbase.io/packages/sdk-go/banner.svg" alt="Fiscalbase para Go: del pedido a la factura autorizada" width="100%"></a>
</p>

# Fiscalbase para Go

Consulta a un contribuyente por RUC o cédula desde tu servidor. Con el mismo cliente puedes calcular la factura de un pedido, emitirla y descargar el XML autorizado y el PDF.

[Consultar un contribuyente](#consulta-un-contribuyente-por-ruc-o-cédula) · [Emitir una factura](#emite-una-factura-en-sandbox) · [Referencia de la API](https://docs.fiscalbase.io/reference) · [In English](#in-english)

## Instalación desde el código fuente

Necesitas Go 1.26.1 o posterior. El módulo se llama `github.com/fiscalbase/sdk-go`; todavía no tiene una versión publicada. Si tienes su código en `../sdk-go`, ejecuta estos comandos **en el módulo de tu aplicación**:

```sh
go mod edit -replace github.com/fiscalbase/sdk-go=../sdk-go
go get github.com/fiscalbase/sdk-go
```

El `replace` hace que Go use esa copia local. Guarda tu clave en `FISCALBASE_API_KEY` del servidor. Los ejemplos usan [Sandbox](https://sandbox.fiscalbase.io/sign-up).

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

	"github.com/fiscalbase/sdk-go"
)

func main() {
	key := os.Getenv("FISCALBASE_API_KEY")
	if !strings.HasPrefix(key, "fb_sandbox_") {
		log.Fatal("Usa una clave de Sandbox")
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

Envía la identificación como texto para conservar los ceros iniciales. Con un RUC, `Name` es la razón social. Con una cédula, es el nombre del titular y `Registration` puede ser `null` si no tiene RUC. Un `404` indica que no se encontró el contribuyente. Si `Stale` es `true`, el SRI no respondió y recibiste una consulta anterior. [Campos de la respuesta](https://docs.fiscalbase.io/reference/catalog-and-contacts#consultar-un-ruc-o-una-cédula).

## Emite una factura en Sandbox

Esta función recibe el cliente de Sandbox anterior y la clave que guardaste con el pedido. Usa `github.com/fiscalbase/sdk-go/contract` para los tipos de comprador, impuestos, líneas y pagos. Las cantidades y los precios son cadenas decimales.

```go
func facturarCafe(ctx context.Context, client *fiscalbase.Client, clavePedido string) (string, error) {
	var venta fiscalbase.CreateInvoice
	err := venta.Buyer.FromFinalConsumerBuyer(contract.FinalConsumerBuyer{
		IdentificationType: "consumidor_final",
	})
	if err != nil {
		return "", err
	}
	var iva contract.InvoiceTaxInput
	if err := iva.FromInvoiceIVAInput(contract.InvoiceIVAInput{Type: "iva", Rate: "iva_15"}); err != nil {
		return "", err
	}
	venta.Lines = []contract.InvoiceLineInput{{
		Description: "Café", Quantity: "1", UnitPrice: "1.00",
		Taxes: []contract.InvoiceTaxInput{iva},
	}}
	venta.Payments = []contract.InvoicePaymentInput{{Method: "sin_sistema_financiero"}}

	previa, err := client.Invoices.Preview(ctx, venta, nil)
	if err != nil {
		return "", err
	}
	factura, err := client.Invoices.Create(ctx, venta, fiscalbase.IssueOptions{
		IdempotencyKey: clavePedido,
		PreviewID:      &previa.Data.PreviewID,
	})
	if err != nil {
		return "", err
	}
	return factura.Data.ID, nil
}
```

La vista previa no emite nada. La primera emisión responde `201`; `pending` significa que el SRI aún no ha autorizado la factura. Antes de emitir, guarda el cuerpo, la clave y las opciones, incluido el `PreviewID`. Si pierdes la respuesta, repite `Create` con esos mismos valores. Cancelar el contexto detiene la espera, no anula el comprobante. Para otro pedido usa otra clave. [Idempotencia](https://docs.fiscalbase.io/reference/idempotency).

## Comprobantes, proformas y archivos

| Para | Método |
| --- | --- |
| Ver el negocio y el ambiente de la clave | `client.Account.Me` |
| Calcular, emitir o corregir un comprobante devuelto | `Preview`, `Create` y `Resubmit` en `Invoices`, `CreditNotes`, `DebitNotes`, `Withholdings`, `PurchaseSettlements` y `DeliveryNotes` |
| Consultar cantidades que aún se pueden acreditar | `client.Invoices.Returnable` |
| Recuperar un comprobante y sus archivos | `client.Documents.Get`, `XML` y `PDF` |
| Gestionar proformas | `client.Quotes.Create`, `List`, `Get`, `Update`, `Delete`, `Send`, `Accept`, `Duplicate`, `PDF` |
| Emitir la factura de una proforma | `client.Quotes.Convert`, con su propia clave de idempotencia |

Una nota de crédito no devuelve dinero en la pasarela de pago. Enviar o aceptar una proforma tampoco emite una factura. Tras la emisión, espera un evento firmado `invoice.authorized` antes de entregar los archivos. `XML` y `PDF` devuelven `[]byte`; si recibes `409 file_not_ready`, vuelve a pedir **el archivo** con el mismo ID.

`Documents.List` devuelve una página. `Iterate` conserva los filtros y pide la siguiente página solo cuando la necesitas:

```go
filtros := fiscalbase.DocumentFilters{
	Status: []contract.EcListDocumentsParamsStatus{"authorized"},
	Type:   []contract.EcListDocumentsParamsType{"invoice"},
}
for doc, err := range client.Documents.Iterate(ctx, &filtros) {
	if err != nil {
		return err
	}
	factura, err := doc.AsInvoice()
	if err != nil {
		return err
	}
	fmt.Println(factura.Number, factura.Total)
}
```

Para las demás operaciones, `client.API` ofrece el contrato público generado. Por ejemplo, `client.API.EcListProductsWithResponse(ctx, nil)` devuelve la respuesta tipada. Usa `EcCreateImportMultipartWithResponse` para enviar los archivos de una importación sin cargarlos todos en memoria. Los métodos sin `WithResponse` entregan un `*http.Response`: cierra `Body` cuando termines. Para consumir eventos en vivo usa `client.API.StreamEvents(ctx, filtros)` y lee `Body` a medida que llegan.

## Errores y reintentos

Cada método de recurso recibe un `context.Context`. Si tiene éxito, `Data`, `StatusCode`, `Header` y `RequestID` describen la respuesta. Para un error HTTP, incluso si un intermediario devuelve texto o un cuerpo vacío:

```go
var fallo *fiscalbase.APIError
if errors.As(err, &fallo) {
	log.Printf("HTTP %d: %s (solicitud %s)", fallo.StatusCode, fallo.Problem.Title, fallo.RequestID)
}
```

`RequestID` da prioridad a `X-Request-ID` y, si falta, usa `request_id` del problema. `Problem.Code` y `Problem.Errors` permiten decidir qué hacer sin depender del título. Una respuesta de éxito vacía donde debía venir un recurso produce `protocol_error`. Las cancelaciones y los plazos vencidos se reconocen con `errors.Is`.

El plazo predeterminado es de 30 segundos por petición, incluidos hasta dos reintentos. Se reintentan lecturas y `POST` con cuerpo JSON reproducible y clave estable ante fallos de conexión, `429`, `500`, `502`, `503`, `504` o `409 idempotency_key_in_progress`. No se reintentan `idempotency_key_reused`, envíos sin clave ni cargas multipart. Si `Retry-After` no cabe en el plazo, recibes el error HTTP original. Por ejemplo, `fiscalbase.New(key, fiscalbase.WithTimeout(10*time.Second), fiscalbase.WithMaxRetries(0))` desactiva los reintentos.

## Verifica la firma del webhook

Pasa los bytes originales de `r.Body`, las cabeceras de la petición y el secreto del endpoint. No necesitas una API key. El helper comprueba la firma, la antigüedad de la entrega, el sobre y que el ID coincida con `Webhook-Id`. No valida todos los campos del recurso.

```go
evento, err := fiscalbase.VerifyWebhook(cuerpoOriginal, r.Header, secreto)
if err != nil {
	return err
}
if evento.Known && evento.Type == "invoice.authorized" {
	var factura contract.Invoice
	if err := json.Unmarshal(evento.Data, &factura); err != nil {
		return err
	}
	// Guarda evento.ID junto con la factura para no procesar dos veces la entrega.
}
```

Un tipo o una versión nuevos y auténticos llegan con `Known == false`; `Data` conserva el JSON recibido. Responde `2xx` después de guardar la entrega. [Webhooks](https://docs.fiscalbase.io/reference/webhooks).

## Ambientes y desarrollo

| Prefijo | Ambiente | Servidor |
| --- | --- | --- |
| `fb_sandbox_` | Simulador sin validez tributaria | `api-sandbox.fiscalbase.io` |
| `fb_test_` | Pruebas del SRI, con habilitación previa | `api.fiscalbase.io` |
| `fb_live_` | Producción | `api.fiscalbase.io` |

`go test ./...` usa respuestas simuladas y no necesita credenciales. `go generate ./...` regenera los tipos y el cliente con Python 3 y la versión fijada de `oapi-codegen`. La copia de la [especificación pública](https://api.fiscalbase.io/openapi.json) en `spec/openapi.json` corresponde a [`sdk-typescript` v1.0.0](https://github.com/fiscalbase/sdk-typescript/tree/v1.0.0). [Licencia Apache 2.0](./LICENSE).

## In English

Look up an Ecuadorian taxpayer by RUC or cédula with `client.Taxpayers.Lookup`; try the fictional Sandbox RUC `1790012345001`. Preview an order, issue it with one stable idempotency key, and wait for a verified `invoice.authorized` event before delivering its XML and PDF. The module is available from source via a local `replace`; there is no published Go release yet.
