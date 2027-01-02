"""Generate the Go bindings from the checked-in, unmodified v1 contract."""
import json
from pathlib import Path
import subprocess
import tempfile

spec = json.loads(Path('spec/openapi.json').read_text())
schemas = spec['components']['schemas']
operations = [(method, path, op) for path, methods in spec['paths'].items()
              for method, op in methods.items()]

# A scalar or a repeated query parameter has one wire representation: repeated
# name=value pairs. Even a single value is representable by a one-element slice.
for _, _, op in operations:
    for param in op.get('parameters', []):
        if param.get('in') == 'query' and 'anyOf' in param['schema']:
            scalar, array = param['schema']['anyOf']
            assert scalar['type'] == array['items']['type'] and array['type'] == 'array'
            param['schema'] = array
            param['schema']['x-go-type-skip-optional-pointer'] = True

# Give the identical document union one name across the list and get APIs.
if 'Document' not in schemas:
    union = schemas['DocumentPage']['properties']['data']['items']
    for _, _, op in operations:
        for response in op['responses'].values():
            media = response.get('content', {}).get('application/json', {})
            if media.get('schema') == union:
                media['schema'] = {'$ref': '#/components/schemas/Document'}
    schemas['Document'] = union
    schemas['DocumentPage']['properties']['data']['items'] = {'$ref': '#/components/schemas/Document'}

# Name invoice input shapes so callers can construct them without numbered
# anonymous union variants. Resubmissions share these exact input schemas.
def lift(schema, name):
    if name in schemas:
        assert schemas[name] == schema
    else:
        schemas[name] = schema.copy()
    schema.clear()
    schema['$ref'] = '#/components/schemas/' + name

for operation in ['CreateInvoice', 'ResubmitInvoice']:
    props = schemas[operation]['properties']
    for branch in props['buyer']['oneOf']:
        kind, = branch['properties']['identification_type']['enum']
        lift(branch, {'consumidor_final': 'FinalConsumerBuyer', 'ruc': 'RUCBuyer',
                      'cedula': 'CedulaBuyer', 'pasaporte': 'PassportBuyer',
                      'exterior': 'ForeignBuyer'}[kind])
    lift(props['buyer'], 'InvoiceBuyer')
    line = props['lines']['items']
    tax = line['properties']['taxes']['items']
    for branch in tax['oneOf']:
        kind, = branch['properties']['type']['enum']
        lift(branch, 'Invoice' + kind.upper() + 'Input')
    lift(tax, 'InvoiceTaxInput')
    lift(line, 'InvoiceLineInput')
    lift(props['payments']['items'], 'InvoicePaymentInput')

with tempfile.NamedTemporaryFile(suffix='.json', mode='w') as f:
    json.dump(spec, f)
    f.flush()
    subprocess.run(['go', 'run', 'github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0',
                    '-config', 'scripts/codegen.yaml', f.name], check=True)

params = spec['components'].get('parameters', {})

def resolve_param(p):
    if '$ref' in p:
        prefix = '#/components/parameters/'
        assert p['$ref'].startswith(prefix)
        return params[p['$ref'][len(prefix):]]
    return p

banner = '// Code generated from spec/openapi.json; DO NOT EDIT.\npackage fiscalbase\n\n'
with Path('routes.gen.go').open('w') as out:
    out.write(banner + 'var requiredKeyPaths = []string{\n')
    for method, path, op in operations:
        if any((rp := resolve_param(p)).get('name', '').lower() == 'idempotency-key' and rp.get('required')
               for p in op.get('parameters', [])):
            assert method == 'post'
            out.write('\t' + json.dumps(path.replace('{id}', '*')) + ',\n')
    out.write('}\n\nvar knownEvents = map[string]struct{}{\n')
    for name in sorted(spec['webhooks']):
        out.write(f'\t"{name}": {{}},\n')
    out.write('}\n')
subprocess.run(['gofmt', '-w', 'routes.gen.go'], check=True)

# Each family has the same public workflow, but the bodies and responses
# differ. Delegate to the generated request builder for each operation.
families = ['Invoice', 'CreditNote', 'DebitNote', 'Withholding', 'DeliveryNote', 'PurchaseSettlement']
with Path('families.gen.go').open('w') as out:
    out.write(banner + 'import ("context"; "github.com/fiscalbase/sdk-go/contract")\n')
    for name in families:
        out.write(f'''
type Create{name} = contract.Create{name}
type Resubmit{name} = contract.Resubmit{name}
type {name}Service struct {{ api contract.ClientInterface }}

// Preview calculates the document without issuing it.
func (s {name}Service) Preview(ctx context.Context, body Create{name}, opts *PreviewOptions) (*Result[contract.{name}Preview], error) {{
    var p contract.EcPreview{name}Params
    if opts != nil {{ p.FiscalbaseEmissionPoint = opts.EmissionPoint }}
    return readJSON[contract.{name}Preview](s.api.EcPreview{name}(ctx, &p, body))
}}

// Create issues the document with the stable key saved for this order.
func (s {name}Service) Create(ctx context.Context, body Create{name}, opts IssueOptions) (*Result[contract.{name}], error) {{
    p := contract.EcCreate{name}Params{{IdempotencyKey:opts.IdempotencyKey, PreviewID:opts.PreviewID, FiscalbaseEmissionPoint:opts.EmissionPoint}}
    return readJSON[contract.{name}](s.api.EcCreate{name}(ctx, &p, body))
}}

// Resubmit sends a correction to a returned document.
func (s {name}Service) Resubmit(ctx context.Context, id string, body Resubmit{name}, key string) (*Result[contract.{name}], error) {{
    return readJSON[contract.{name}](s.api.EcResubmit{name}(ctx, id, &contract.EcResubmit{name}Params{{IdempotencyKey:key}}, body))
}}
''')
subprocess.run(['gofmt', '-w', 'families.gen.go'], check=True)
