"""Import the local SDK from a fresh Go module and compile-check every Go block in README.md and docs/workflows.md."""
from pathlib import Path
import re
import subprocess
import tempfile

root = Path(__file__).resolve().parents[1]
doc_files = [root / "README.md", root / "docs" / "workflows.md"]

blocks: list[tuple[str, int, str]] = []
for doc in doc_files:
    text = doc.read_text(encoding="utf-8")
    rel = doc.relative_to(root).as_posix()
    found = re.findall(r"```go\n(.*?)\n```", text, re.S)
    if not found:
        raise SystemExit(f"expected at least one ```go block in {rel}")
    for index, code in enumerate(found, start=1):
        blocks.append((rel, index, code))

with tempfile.TemporaryDirectory(prefix="fiscalbase-go-examples-") as directory:
    temp = Path(directory)

    def run(*args: str) -> None:
        subprocess.run(args, cwd=temp, check=True)

    for rel, index, code in blocks:
        slug = re.sub(r"[^a-zA-Z0-9]+", "_", rel).strip("_").lower()
        pkg_dir = temp / f"ex_{slug}_{index:02d}"
        pkg_dir.mkdir(parents=True, exist_ok=True)
        (pkg_dir / "main.go").write_text(code + "\n", encoding="utf-8")

    # Also keep an integration test exercising preview -> create from a fresh consumer module.
    smoke_dir = temp / "smoke"
    smoke_dir.mkdir(parents=True, exist_ok=True)
    (smoke_dir / "smoke_test.go").write_text(
        '''package smoke_test

import (
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	fiscalbase "github.com/fiscalbase/sdk-go"
	"github.com/fiscalbase/sdk-go/contract"
)

type fake func(*http.Request) (*http.Response, error)

func (f fake) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestConsumerModuleWorkflow(t *testing.T) {
	var preview any
	client, err := fiscalbase.New("fb_sandbox_fixture", fiscalbase.WithTransport(fake(func(r *http.Request) (*http.Response, error) {
		var body any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		status, result := 200, `{"preview_id":"preview"}`
		switch r.URL.Path {
		case "/v1/ec/invoices/preview":
			preview = body
		case "/v1/ec/invoices":
			if !reflect.DeepEqual(body, preview) || r.URL.Query().Get("preview_id") != "preview" || r.Header.Get("Idempotency-Key") != "pedido-1041" {
				t.Fatal("issuance changed the preview or key")
			}
			status, result = 201, `{"id":"factura","status":"pending"}`
		default:
			t.Fatalf("unexpected request: %s", r.URL)
		}
		return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(result))}, nil
	})))
	if err != nil {
		t.Fatal(err)
	}

	var venta fiscalbase.CreateInvoice
	if err := venta.Buyer.FromFinalConsumerBuyer(contract.FinalConsumerBuyer{IdentificationType: "consumidor_final"}); err != nil {
		t.Fatal(err)
	}
	var iva contract.InvoiceTaxInput
	if err := iva.FromInvoiceIVAInput(contract.InvoiceIVAInput{Type: "iva", Rate: "iva_15"}); err != nil {
		t.Fatal(err)
	}
	venta.Lines = []contract.InvoiceLineInput{{
		Description: "Café",
		Quantity:    "1",
		UnitPrice:   "1.00",
		Taxes:       []contract.InvoiceTaxInput{iva},
	}}
	venta.Payments = []contract.InvoicePaymentInput{{Method: "sin_sistema_financiero"}}

	previa, err := client.Invoices.Preview(t.Context(), venta, nil)
	if err != nil {
		t.Fatal(err)
	}
	factura, err := client.Invoices.Create(t.Context(), venta, fiscalbase.IssueOptions{
		IdempotencyKey: "pedido-1041",
		PreviewID:      &previa.Data.PreviewID,
	})
	if err != nil || factura.Data.ID != "factura" {
		t.Fatal(factura, err)
	}
}
''',
        encoding="utf-8",
    )

    run("go", "mod", "init", "example.com/merchant")
    run("go", "mod", "edit", "-replace", f"github.com/fiscalbase/sdk-go={root}")
    run("go", "get", "github.com/fiscalbase/sdk-go")
    run("go", "mod", "tidy")
    run("go", "build", "./...")
    run("go", "vet", "./...")
    run("go", "test", "./smoke")
    print(f"Verified {len(blocks)} Go code blocks across {[p.relative_to(root).as_posix() for p in doc_files]}")
