// Command apigen generates endpoint definitions (endpoints_gen.go) from a
// pinned, curated OpenAPI document and a manifest that selects operations.
//
// The document is read as written, through yaml.v3, on purpose: endpoint
// definitions must name the component schemas the document itself associates
// with each operation, so unresolved $refs are the input. A resolver such as
// kin-openapi would erase exactly the names this generator must preserve.
//
// Every rule violation is a curation-contract failure, so generation aborts
// loudly instead of emitting:
//
//	rule 1  a manifest operation id must exist in the document
//	rule 2  a manifest res_code must exist for that operation
//	rule 3  request and success schemas must be component $refs, or arrays of
//	        one, and the referenced schema must exist
//	rule 4  path placeholders {x} must match declared in:path parameters
//
// The emitted file references the model types oapi-codegen generates in the
// same package: a drifted model set breaks the build, which is the drift check
// itself.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/format"
	"os"
	"regexp"
	"sort"
	"strings"
	"text/template"
	"unicode"

	"gopkg.in/yaml.v3"
)

func main() {
	manifestPath := flag.String("manifest", "", "manifest yaml path")
	specPath := flag.String("spec", "", "curated OpenAPI document path")
	outPath := flag.String("out", "", "generated go file path")
	flag.Parse()
	if *manifestPath == "" || *specPath == "" || *outPath == "" {
		fmt.Fprintln(os.Stderr, "usage: apigen -manifest FILE -spec FILE -out FILE")
		os.Exit(2)
	}
	if err := run(*manifestPath, *specPath, *outPath); err != nil {
		fmt.Fprintf(os.Stderr, "apigen: %v\n", err)
		os.Exit(1)
	}
}

type manifest struct {
	Package    string `yaml:"package"`
	DocsBase   string `yaml:"docs_base"`
	OpPrefix   string `yaml:"op_prefix"`
	Operations []struct {
		ID      string `yaml:"id"`
		Go      string `yaml:"go"`
		ResCode string `yaml:"res_code"`
	} `yaml:"operations"`
}

type document struct {
	Paths      yaml.Node `yaml:"paths"`
	Components struct {
		Schemas   map[string]yaml.Node `yaml:"schemas"`
		Responses map[string]yaml.Node `yaml:"responses"`
	} `yaml:"components"`
}

type operation struct {
	OperationID string `yaml:"operationId"`
	Parameters  []struct {
		In   string `yaml:"in"`
		Name string `yaml:"name"`
	} `yaml:"parameters"`
	RequestBody *struct {
		Content map[string]struct {
			Schema yaml.Node `yaml:"schema"`
		} `yaml:"content"`
	} `yaml:"requestBody"`
	Responses yaml.Node `yaml:"responses"`
}

// schemaView reads only what the curation contract needs from a schema node.
type schemaView struct {
	Ref   string      `yaml:"$ref"`
	Type  string      `yaml:"type"`
	Items *schemaView `yaml:"items"`
}

type definition struct {
	Go, Req, Res, MethodConst, Path, Op string
}

var httpMethods = map[string]string{
	"get":    "http.MethodGet",
	"post":   "http.MethodPost",
	"put":    "http.MethodPut",
	"delete": "http.MethodDelete",
	"patch":  "http.MethodPatch",
	"head":   "http.MethodHead",
}

var placeholder = regexp.MustCompile(`\{([^}]*)\}`)

type indexedOp struct {
	methodConst string
	path        string
	op          *operation
}

func run(manifestPath, specPath, outPath string) error {
	var man manifest
	if err := loadYAML(manifestPath, &man); err != nil {
		return fmt.Errorf("manifest: %w", err)
	}
	var doc document
	if err := loadYAML(specPath, &doc); err != nil {
		return fmt.Errorf("document: %w", err)
	}

	index, err := indexOperations(&doc.Paths)
	if err != nil {
		return err
	}

	seen := map[string]bool{}
	var defs []definition
	for _, entry := range man.Operations {
		if seen[entry.Go] {
			return fmt.Errorf("rule 1: duplicate go name %q", entry.Go)
		}
		seen[entry.Go] = true

		hit, ok := index[entry.ID]
		if !ok {
			return fmt.Errorf("rule 1: operation %q not in the document", entry.ID)
		}

		declared := map[string]bool{}
		for _, p := range hit.op.Parameters {
			if p.In == "path" {
				declared[p.Name] = true
			}
		}
		for _, m := range placeholder.FindAllStringSubmatch(hit.path, -1) {
			if !declared[m[1]] {
				return fmt.Errorf("rule 4: %s: placeholder {%s} has no declared path parameter", entry.ID, m[1])
			}
			delete(declared, m[1])
		}
		if len(declared) > 0 {
			names := make([]string, 0, len(declared))
			for n := range declared {
				names = append(names, n)
			}
			sort.Strings(names)
			return fmt.Errorf("rule 4: %s: declared path params %s unused in path template", entry.ID, strings.Join(names, ", "))
		}

		var req *yaml.Node
		if hit.op.RequestBody != nil {
			if body, ok := hit.op.RequestBody.Content["application/json"]; ok {
				req = &body.Schema
			}
		}
		reqGo, err := goSchema(req, doc.Components.Schemas, entry.ID+" request", true)
		if err != nil {
			return err
		}

		resp, err := responseNode(hit.op, entry.ResCode, doc.Components.Responses)
		if err != nil {
			return fmt.Errorf("%s: %w", entry.ID, err)
		}
		var res *yaml.Node
		if body, ok := responseJSON(resp); ok {
			res = &body
		}
		resGo, err := goSchema(res, doc.Components.Schemas, entry.ID+fmt.Sprintf(" response %s", entry.ResCode), false)
		if err != nil {
			return err
		}

		defs = append(defs, definition{
			Go: entry.Go, Req: reqGo, Res: resGo,
			MethodConst: hit.methodConst, Path: hit.path,
			Op: man.OpPrefix + ":" + entry.Go,
		})
	}

	out, err := render(man, defs)
	if err != nil {
		return err
	}
	return os.WriteFile(outPath, out, 0o644)
}

func loadYAML(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return yaml.Unmarshal(data, v)
}

func indexOperations(paths *yaml.Node) (map[string]*indexedOp, error) {
	index := map[string]*indexedOp{}
	if paths.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("paths is not a mapping")
	}
	for i := 0; i+1 < len(paths.Content); i += 2 {
		path := paths.Content[i].Value
		item := paths.Content[i+1]
		if item.Kind != yaml.MappingNode {
			continue
		}
		for j := 0; j+1 < len(item.Content); j += 2 {
			method := item.Content[j].Value
			methodConst, isMethod := httpMethods[method]
			if !isMethod {
				continue
			}
			var op operation
			if err := item.Content[j+1].Decode(&op); err != nil {
				return nil, fmt.Errorf("%s %s: %w", method, path, err)
			}
			if op.OperationID == "" {
				continue // no curation anchor: invisible to apigen by design
			}
			index[op.OperationID] = &indexedOp{methodConst: methodConst, path: path, op: &op}
		}
	}
	return index, nil
}

// responseNode finds the response for code, following one
// #/components/responses/ indirection.
func responseNode(op *operation, code string, components map[string]yaml.Node) (*yaml.Node, error) {
	if op.Responses.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("rule 2: response %s not in the document", code)
	}
	for i := 0; i+1 < len(op.Responses.Content); i += 2 {
		if op.Responses.Content[i].Value != code {
			continue
		}
		node := op.Responses.Content[i+1]
		var inline struct {
			Ref string `yaml:"$ref"`
		}
		if err := node.Decode(&inline); err != nil {
			return nil, err
		}
		if inline.Ref == "" {
			return node, nil
		}
		key := strings.TrimPrefix(inline.Ref, "#/components/responses/")
		target, ok := components[key]
		if !ok {
			return nil, fmt.Errorf("rule 2: response ref %q not in components", inline.Ref)
		}
		return &target, nil
	}
	return nil, fmt.Errorf("rule 2: response %s not in the document", code)
}

func responseJSON(resp *yaml.Node) (yaml.Node, bool) {
	var content struct {
		Content map[string]struct {
			Schema yaml.Node `yaml:"schema"`
		} `yaml:"content"`
	}
	if err := resp.Decode(&content); err != nil {
		return yaml.Node{}, false
	}
	body, ok := content.Content["application/json"]
	if !ok {
		return yaml.Node{}, false
	}
	return body.Schema, true
}

// goSchema maps a document schema to the generated Go type name. The naming
// rule matches oapi-codegen's normalisation for component schema names; a
// divergence breaks the build, which is the check.
func goSchema(n *yaml.Node, schemas map[string]yaml.Node, where string, allowNone bool) (string, error) {
	if n == nil || n.Kind == 0 {
		if allowNone {
			return "struct{}", nil
		}
		return "", fmt.Errorf("rule 3: %s: no application/json schema", where)
	}
	var v schemaView
	if err := n.Decode(&v); err != nil {
		return "", err
	}
	if key, ok := schemaKey(v.Ref, schemas); ok {
		return goName(key), nil
	}
	if v.Type == "array" && v.Items != nil {
		if key, ok := schemaKey(v.Items.Ref, schemas); ok {
			return "[]" + goName(key), nil
		}
	}
	return "", fmt.Errorf("rule 3: %s: schema is neither a component $ref nor an array of one", where)
}

func schemaKey(ref string, schemas map[string]yaml.Node) (string, bool) {
	const prefix = "#/components/schemas/"
	if !strings.HasPrefix(ref, prefix) {
		return "", false
	}
	key := strings.TrimPrefix(ref, prefix)
	if _, ok := schemas[key]; !ok {
		return "", false
	}
	return key, true
}

func goName(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

const tmpl = `// Code generated by apigen from a pinned, curated document and a manifest. DO NOT EDIT.

package {{.Package}}

import (
	"net/http"

	"spike/infrapigen/transport"
)

const docsBase = {{printf "%q" .DocsBase}}

var (
{{- range .Defs}}
	{{.Go}} = transport.Op[{{.Req}}, {{.Res}}]{
		Op:     {{printf "%q" .Op}},
		Method: {{.MethodConst}},
		Path:   {{printf "%q" .Path}},
		Docs:   docsBase,
	}
{{end}}
)
`

type renderInput struct {
	Package, DocsBase string
	Defs              []definition
}

func render(man manifest, defs []definition) ([]byte, error) {
	var buf bytes.Buffer
	if err := template.Must(template.New("endpoints").Parse(tmpl)).Execute(&buf, renderInput{
		Package:  man.Package,
		DocsBase: man.DocsBase,
		Defs:     defs,
	}); err != nil {
		return nil, err
	}
	return format.Source(buf.Bytes())
}
