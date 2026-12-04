package fiscalbase

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/fiscalbase/sdk-go/contract"
	"github.com/oapi-codegen/runtime/types"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func response(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}
func newMock(t *testing.T, send roundTripFunc, opts ...Option) *Client {
	t.Helper()
	c, err := New("fb_sandbox_fixture", append(opts, WithTransport(send))...)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func equalJSON(t *testing.T, a, b []byte) {
	t.Helper()
	var x, y any
	if err := json.Unmarshal(a, &x); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &y); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(x, y) {
		t.Errorf("wire JSON differs:\n got %s\nwant %s", a, b)
	}
}

// Drive each generated typed method using the public spec, independently of
// the generator. In particular, check that JSON examples survive a typed
// decode/encode: dropped union fields and lost explicit nulls break requests.
func TestPublicContract(t *testing.T) {
	var spec struct {
		Paths map[string]map[string]struct {
			OperationID string `json:"operationId"`
			RequestBody *exampleBody
			Responses   map[string]exampleBody
		}
	}
	data, err := os.ReadFile("spec/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &spec); err != nil {
		t.Fatal(err)
	}
	segment := regexp.MustCompile(`\{([^}]+)\}`)
	for path, methods := range spec.Paths {
		for verb, op := range methods {
			t.Run(op.OperationID, func(t *testing.T) {
				id := strings.NewReplacer("Xml", "XML", "Pdf", "PDF", "Sri", "SRI").Replace(op.OperationID)
				name := strings.ToUpper(id[:1]) + id[1:]
				var example json.RawMessage
				if op.RequestBody != nil {
					example = op.RequestBody.Content["application/json"].Example
				}
				calls := 0
				status, reply := 200, "{}"
				client := newMock(t, func(r *http.Request) (*http.Response, error) {
					calls++
					if r.Method != strings.ToUpper(verb) || r.URL.Path != segment.ReplaceAllString(path, "param-$1") {
						t.Fatalf("%s %s", r.Method, r.URL)
					}
					if len(example) > 0 {
						wire, err := io.ReadAll(r.Body)
						if err != nil {
							t.Fatal(err)
						}
						equalJSON(t, wire, example)
					}
					res := response(status, reply)
					res.Header.Set("Content-Type", "application/json")
					return res, nil
				})
				method := reflect.ValueOf(client.API.ClientInterface).MethodByName(name)
				if !method.IsValid() {
					t.Fatalf("missing generated operation %s", name)
				}
				args := []reflect.Value{reflect.ValueOf(t.Context())}
				for _, m := range segment.FindAllStringSubmatch(path, -1) {
					args = append(args, reflect.ValueOf("param-"+m[1]).Convert(method.Type().In(len(args))))
				}
				for len(args) < method.Type().NumIn()-1 {
					typ := method.Type().In(len(args))
					if typ.Kind() == reflect.Pointer {
						p := reflect.New(typ.Elem())
						key := p.Elem().FieldByName("IdempotencyKey")
						if key.IsValid() && key.Kind() == reflect.String {
							key.SetString("order-1")
						}
						args = append(args, p)
					} else {
						value := reflect.New(typ)
						if len(example) > 0 {
							if err := json.Unmarshal(example, value.Interface()); err != nil {
								t.Fatal(err)
							}
						}
						args = append(args, value.Elem())
					}
				}
				out := method.Call(args)
				if !out[1].IsNil() {
					t.Fatal(out[1].Interface())
				}
				out[0].Interface().(*http.Response).Body.Close()
				if calls != 1 {
					t.Fatalf("got %d calls", calls)
				}
				parsed := reflect.ValueOf(client.API).MethodByName(name + "WithResponse")
				for code, res := range op.Responses {
					media, ok := res.Content["application/json"]
					if !strings.HasPrefix(code, "2") || !ok {
						continue
					}
					status, err = strconv.Atoi(code)
					if err != nil {
						t.Fatal(err)
					}
					reply = "{}"
					if len(media.Example) > 0 {
						reply = string(media.Example)
					}
					result := parsed.Call(args)
					if !result[1].IsNil() {
						t.Fatalf("public HTTP %s response: %v", code, result[1].Interface())
					}
					if body := result[0].Elem().FieldByName("JSON" + code); !body.IsValid() || body.IsNil() {
						t.Fatalf("missing typed HTTP %s response", code)
					}
				}
			})
		}
	}
}

type exampleBody struct {
	Content map[string]struct{ Example json.RawMessage }
}

func TestTypedMultipartImport(t *testing.T) {
	files := []types.File{{}, {}}
	files[0].InitFromBytes([]byte("<factura/>"), "factura.xml")
	files[1].InitFromBytes([]byte("001"), "claves.txt")
	c := newMock(t, func(r *http.Request) (*http.Response, error) {
		if r.Method != "POST" || r.URL.Path != "/v1/ec/imports" {
			t.Fatal(r.URL)
		}
		m, err := r.MultipartReader()
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			p, err := m.NextPart()
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(p)
			if err != nil {
				t.Fatal(err)
			}
			want, _ := file.Bytes()
			if p.FormName() != "file" || p.FileName() != file.Filename() || string(data) != string(want) {
				t.Fatal(p.Header, string(data))
			}
		}
		if _, err = m.NextPart(); err != io.EOF {
			t.Fatal(err)
		}
		resp := response(201, `{"id":"import"}`)
		resp.Header.Set("Content-Type", "application/json")
		return resp, nil
	})
	body := contract.EcCreateImportMultipartRequestBody{File: files}
	r, err := c.API.EcCreateImportMultipartWithResponse(t.Context(), nil, body)
	if err != nil || r.JSON201.ID != "import" {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.API.EcCreateImportMultipartWithResponse(ctx, nil, body); err == nil {
		t.Fatal("ignored cancellation")
	}
}

func TestEnvironments(t *testing.T) {
	for prefix, host := range map[string]string{"sandbox": "api-sandbox.fiscalbase.io", "test": "api.fiscalbase.io", "live": "api.fiscalbase.io"} {
		key := "fb_" + prefix + "_fixture"
		c, err := New(key, WithTransport(roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host != host || r.URL.Scheme != "https" || r.Header.Get("Authorization") != "Bearer "+key {
				t.Fatal("incorrect origin or authentication")
			}
			return response(200, "{}"), nil
		})))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = c.Account.Me(t.Context()); err != nil {
			t.Fatal(err)
		}
		_, err = c.API.GetMe(t.Context(), func(_ context.Context, r *http.Request) error { r.URL.Host = "elsewhere.example"; return nil })
		if err == nil {
			t.Fatal("accepted a different origin")
		}
	}
	for _, key := range []string{"", "fb_live_", "fb_live_ a", "fb_local_x", "sandbox_x"} {
		if _, err := New(key); err == nil {
			t.Fatal("accepted invalid key")
		}
	}
}
