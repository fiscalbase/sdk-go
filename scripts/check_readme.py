"""Import the local SDK from a fresh Go module and exercise the README examples."""
from pathlib import Path
import re
import subprocess
import tempfile

root = Path(__file__).resolve().parents[1]
lookup, invoice, iterate, problems, webhook = re.findall(
    r"```go\n(.*?)\n```", (root / "README.md").read_text(), re.S
)
source = lookup.replace('"fmt"', '''"fmt"
    "encoding/json"
    "errors"
    "net/http"
    "github.com/fiscalbase/sdk-go/contract"''')
source += "\n" + invoice
source += "\nfunc scan(ctx context.Context, client *fiscalbase.Client) error {\n" + iterate + "\nreturn nil\n}"
source += "\nfunc report(err error) {\n" + problems + "\n}"
source += "\nfunc receive(cuerpoOriginal []byte, r *http.Request, secreto string) error {\n" + webhook + "\nreturn nil\n}"

with tempfile.TemporaryDirectory(prefix="fiscalbase-go-example-") as directory:
    def run(*args):
        subprocess.run(args, cwd=directory, check=True)

    Path(directory, "main.go").write_text(source)
    Path(directory, "main_test.go").write_text('''package main
import (
    "encoding/json"
    "io"
    "net/http"
    "reflect"
    "strings"
    "testing"
    "github.com/fiscalbase/sdk-go"
)
type fake func(*http.Request) (*http.Response, error)
func (f fake) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestReadme(t *testing.T) {
    var preview any
    c, err := fiscalbase.New("fb_sandbox_fixture", fiscalbase.WithTransport(fake(func(r *http.Request) (*http.Response,error) {
        var body any
        if err:=json.NewDecoder(r.Body).Decode(&body); err!=nil { t.Fatal(err) }
        status, result := 200, `{"preview_id":"preview"}`
        switch r.URL.Path {
        case "/v1/ec/invoices/preview": preview=body
        case "/v1/ec/invoices":
            if !reflect.DeepEqual(body,preview) || r.URL.Query().Get("preview_id")!="preview" || r.Header.Get("Idempotency-Key")!="pedido-1041" { t.Fatal("issuance changed the preview or key") }
            status,result=201,`{"id":"factura","status":"pending"}`
        default: t.Fatalf("unexpected request: %s",r.URL)
        }
        return &http.Response{StatusCode:status,Header:make(http.Header),Body:io.NopCloser(strings.NewReader(result))},nil
    })))
    if err!=nil {t.Fatal(err)}
    id,err:=facturarCafe(t.Context(),c,"pedido-1041")
    if err!=nil || id!="factura" {t.Fatal(id,err)}
}
''')
    run("go", "mod", "init", "example.com/merchant")
    run("go", "mod", "edit", "-replace", f"github.com/fiscalbase/sdk-go={root}")
    run("go", "get", "github.com/fiscalbase/sdk-go")
    run("go", "test", "./...")
