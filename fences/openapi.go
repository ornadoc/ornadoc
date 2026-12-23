package fences

import (
	"fmt"
	"html"
	"regexp"
	"slices"
	"strings"

	"github.com/ornadoc/ornadoc/core"
)

// ```openapi
// openapi: 3.0.0
// info: {title: Pet Store, version: 1.0.0}
// paths: ...
// ```
// Swagger 2.0 and OpenAPI 3.x, YAML or JSON. Rendered as static HTML.
func init() {
	core.RegisterFence("openapi", core.Directive{Render: renderOpenAPI, Options: []string{"title"}, CSS: openapiCSS})
}

var httpMethods = []string{"get", "post", "put", "patch", "delete", "head", "options", "trace"}

type apiDoc struct {
	ctx     *core.Context
	spec    *omap
	out     strings.Builder
	schemas *omap
}

func renderOpenAPI(ctx *core.Context, b *core.Block) (string, error) {
	spec, err := parseOrdered(b.Body)
	if err != nil {
		return "", fmt.Errorf("spec: %w", err)
	}
	if spec.get("openapi") == nil && spec.get("swagger") == nil {
		return "", fmt.Errorf("not an OpenAPI document: missing `openapi:` or `swagger:` version")
	}
	style, err := b.Style()
	if err != nil {
		return "", err
	}
	d := &apiDoc{ctx: ctx, spec: spec, schemas: spec.obj("components").obj("schemas")}
	if d.schemas == nil {
		d.schemas = spec.obj("definitions") // Swagger 2
	}
	d.out.WriteString(`<div class="orna-openapi"` + style + `>`)
	if err := d.header(ctx.Vars(b.Attrs["title"])); err != nil {
		return "", err
	}
	if err := d.operations(); err != nil {
		return "", err
	}
	if err := d.schemaSection(); err != nil {
		return "", err
	}
	d.out.WriteString(`</div>`)
	return d.out.String(), nil
}

func (d *apiDoc) md(s string) error {
	if s == "" {
		return nil
	}
	h, err := d.ctx.Markdown(s)
	d.out.WriteString(`<div class="orna-api-desc">` + h + `</div>`)
	return err
}

func (d *apiDoc) header(title string) error {
	info := d.spec.obj("info")
	if title == "" {
		title = info.str("title")
	}
	d.out.WriteString(`<div class="orna-api-head"><div class="orna-api-title">` + esc(title))
	if v := info.str("version"); v != "" {
		d.out.WriteString(` <span class="orna-api-ver">` + esc(v) + `</span>`)
	}
	d.out.WriteString(`</div>`)
	if err := d.md(info.str("description")); err != nil {
		return err
	}
	var servers []string
	for _, s := range d.spec.list("servers") {
		if o, ok := s.(*omap); ok && o.str("url") != "" {
			servers = append(servers, `<code>`+esc(o.str("url"))+`</code>`)
		}
	}
	if host := d.spec.str("host"); host != "" { // Swagger 2
		servers = append(servers, `<code>`+esc(host+d.spec.str("basePath"))+`</code>`)
	}
	if len(servers) > 0 {
		d.out.WriteString(`<div class="orna-api-servers">Servers: ` + strings.Join(servers, " ") + `</div>`)
	}
	d.out.WriteString(`</div>`)
	return nil
}

type apiOp struct {
	method, path string
	op           *omap
	shared       []any // path-level parameters
}

// operations renders endpoints grouped by their first tag, in spec order.
func (d *apiDoc) operations() error {
	groups := map[string][]apiOp{}
	var order []string
	for _, t := range d.spec.list("tags") {
		if o, ok := t.(*omap); ok && !slices.Contains(order, o.str("name")) {
			order = append(order, o.str("name"))
		}
	}
	paths := d.spec.obj("paths")
	if paths == nil {
		return nil
	}
	for _, p := range paths.keys {
		item := paths.obj(p)
		for _, m := range httpMethods {
			op := item.obj(m)
			if op == nil {
				continue
			}
			tag := "Endpoints"
			if tags := op.list("tags"); len(tags) > 0 {
				tag = fmt.Sprint(tags[0])
			}
			if !slices.Contains(order, tag) {
				order = append(order, tag)
			}
			groups[tag] = append(groups[tag], apiOp{m, p, op, item.list("parameters")})
		}
	}
	for _, tag := range order {
		if len(groups[tag]) == 0 {
			continue
		}
		// The heading stays on the same printed page as the first operation.
		d.out.WriteString(`<div class="orna-api-keep"><div class="orna-api-tag">` + esc(tag) + `</div>`)
		for _, t := range d.spec.list("tags") {
			if o, ok := t.(*omap); ok && o.str("name") == tag {
				if err := d.md(o.str("description")); err != nil {
					return err
				}
			}
		}
		for i, op := range groups[tag] {
			if err := d.operation(op); err != nil {
				return err
			}
			if i == 0 {
				d.out.WriteString(`</div>`)
			}
		}
	}
	return nil
}

func (d *apiDoc) operation(o apiOp) error {
	cls := "orna-api-op orna-api-m-" + o.method
	if o.op.get("deprecated") == true {
		cls += " orna-api-deprecated"
	}
	d.out.WriteString(`<div class="` + cls + `"><div class="orna-api-line"><span class="orna-api-method">` +
		strings.ToUpper(o.method) + `</span><code class="orna-api-path">` + esc(o.path) + `</code><span class="orna-api-sum">` +
		esc(o.op.str("summary")) + `</span></div>`)
	if err := d.md(o.op.str("description")); err != nil {
		return err
	}
	var rows [][]string
	var body *omap
	for _, pm := range d.params(o) {
		if pm.str("in") == "body" { // Swagger 2 body parameter
			body = pm.obj("schema")
			continue
		}
		typ := d.typeOf(pm.get("schema"), 0)
		if typ == "" {
			typ = esc(pm.str("type"))
		}
		req := ""
		if pm.get("required") == true {
			req = "yes"
		}
		desc, err := d.ctx.Markdown(pm.str("description"))
		if err != nil {
			return err
		}
		rows = append(rows, []string{`<code>` + esc(pm.str("name")) + `</code>`, esc(pm.str("in")), typ, req, desc})
	}
	if len(rows) > 0 {
		d.table("Parameters", []string{"Name", "In", "Type", "Required", "Description"}, rows)
	}
	if rb := d.deref(o.op.get("requestBody")); rb != nil {
		for _, ct := range rb.obj("content").keysOrNil() {
			d.out.WriteString(`<div class="orna-api-sub">Request body <code>` + esc(ct) + `</code></div>`)
			if err := d.schemaView(rb.obj("content").obj(ct).get("schema")); err != nil {
				return err
			}
		}
	} else if body != nil {
		d.out.WriteString(`<div class="orna-api-sub">Request body</div>`)
		if err := d.schemaView(body); err != nil {
			return err
		}
	}
	if resp := o.op.obj("responses"); resp != nil {
		var rrows [][]string
		for _, code := range resp.keys {
			r := d.deref(resp.get(code))
			schema := r.get("schema") // Swagger 2
			if c := r.obj("content"); c != nil && len(c.keys) > 0 {
				schema = c.obj(c.keys[0]).get("schema")
			}
			desc, err := d.ctx.Markdown(r.str("description"))
			if err != nil {
				return err
			}
			rrows = append(rrows, []string{`<span class="orna-api-code c` + esc(firstChar(code)) + `">` + esc(code) + `</span>`, desc, d.typeOf(schema, 0)})
		}
		d.table("Responses", []string{"Code", "Description", "Schema"}, rrows)
	}
	d.out.WriteString(`</div>`)
	return nil
}

// params lists an operation's parameters: the path's, except those it overrides
// (same name and place), then its own.
func (d *apiDoc) params(o apiOp) []*omap {
	var own, out []*omap
	for _, p := range o.op.list("parameters") {
		if pm := d.deref(p); pm != nil {
			own = append(own, pm)
		}
	}
	for _, p := range o.shared {
		pm := d.deref(p)
		if pm != nil && !slices.ContainsFunc(own, func(q *omap) bool {
			return q.str("name") == pm.str("name") && q.str("in") == pm.str("in")
		}) {
			out = append(out, pm)
		}
	}
	return append(out, own...)
}

func (m *omap) keysOrNil() []string {
	if m == nil {
		return nil
	}
	return m.keys
}

// schemaView shows a $ref as a link, or an inline object's properties.
func (d *apiDoc) schemaView(s any) error {
	o, _ := s.(*omap)
	if o == nil {
		return nil
	}
	if o.get("$ref") != nil || o.obj("properties") == nil {
		d.out.WriteString(`<div class="orna-api-type">` + d.typeOf(o, 0) + `</div>`)
		return nil
	}
	return d.properties(o)
}

func (d *apiDoc) properties(o *omap) error {
	props := o.obj("properties")
	if props == nil {
		return nil
	}
	required := map[string]bool{}
	for _, r := range o.list("required") {
		required[fmt.Sprint(r)] = true
	}
	var rows [][]string
	for _, name := range props.keys {
		p := props.obj(name)
		req := ""
		if required[name] {
			req = "yes"
		}
		desc, err := d.ctx.Markdown(p.str("description"))
		if err != nil {
			return err
		}
		rows = append(rows, []string{`<code>` + esc(name) + `</code>`, d.typeOf(p, 0), req, desc})
	}
	d.table("", []string{"Property", "Type", "Required", "Description"}, rows)
	return nil
}

// typeOf describes a schema in one line. Refs become links and are never
// followed, so recursive schemas cannot loop.
func (d *apiDoc) typeOf(s any, depth int) string {
	o, _ := s.(*omap)
	if o == nil || depth > 6 {
		return ""
	}
	if ref := o.str("$ref"); ref != "" {
		name := refName(ref)
		return `<a href="#schema-` + slug(name) + `">` + esc(name) + `</a>`
	}
	for _, k := range []string{"oneOf", "anyOf", "allOf"} {
		if l := o.list(k); len(l) > 0 {
			sep := " | "
			if k == "allOf" {
				sep = " & "
			}
			parts := make([]string, len(l))
			for i, x := range l {
				parts[i] = d.typeOf(x, depth+1)
			}
			return strings.Join(parts, sep)
		}
	}
	t := o.str("type")
	if l := o.list("type"); len(l) > 0 { // OpenAPI 3.1: type: [string, "null"]
		names := make([]string, len(l))
		for i, x := range l {
			names[i] = fmt.Sprint(x)
		}
		t = strings.Join(names, " | ")
	}
	switch {
	case t == "array":
		t = "array of " + d.typeOf(o.get("items"), depth+1)
	case t == "" && o.obj("properties") != nil:
		t = "object"
	default:
		t = esc(t)
	}
	if f := o.str("format"); f != "" {
		t += " <small>(" + esc(f) + ")</small>"
	}
	if e := o.list("enum"); len(e) > 0 {
		vals := make([]string, len(e))
		for i, v := range e {
			vals[i] = esc(fmt.Sprint(v))
		}
		t += ` <small>enum: ` + strings.Join(vals, ", ") + `</small>`
	}
	return t
}

func (d *apiDoc) schemaSection() error {
	if d.schemas == nil || len(d.schemas.keys) == 0 {
		return nil
	}
	d.out.WriteString(`<div class="orna-api-keep"><div class="orna-api-tag">Schemas</div>`)
	for i, name := range d.schemas.keys {
		s := d.schemas.obj(name)
		d.out.WriteString(`<div class="orna-api-schema" id="schema-` + slug(name) + `"><div class="orna-api-schema-name">` + esc(name) +
			` <small>` + d.typeOf(withoutProps(s), 0) + `</small></div>`)
		if err := d.md(s.str("description")); err != nil {
			return err
		}
		if err := d.properties(s); err != nil {
			return err
		}
		d.out.WriteString(`</div>`)
		if i == 0 {
			d.out.WriteString(`</div>`)
		}
	}
	return nil
}

// withoutProps hides "object" noise in schema headers but keeps type info.
func withoutProps(s *omap) *omap {
	if s == nil || s.obj("properties") == nil {
		return s
	}
	return &omap{}
}

// deref resolves a local "#/..." $ref one level (parameters, responses, bodies).
func (d *apiDoc) deref(v any) *omap {
	o, _ := v.(*omap)
	for range 5 { // a ref to a ref is allowed, a cycle is not
		ref := o.str("$ref")
		if !strings.HasPrefix(ref, "#/") {
			return o
		}
		cur := d.spec
		for part := range strings.SplitSeq(ref[2:], "/") {
			cur = cur.obj(strings.NewReplacer("~1", "/", "~0", "~").Replace(part))
		}
		o = cur
	}
	return o
}

func (d *apiDoc) table(title string, head []string, rows [][]string) {
	if title != "" {
		d.out.WriteString(`<div class="orna-api-sub">` + title + `</div>`)
	}
	d.out.WriteString(`<div class="orna-wide"><table class="orna-api-table"><thead><tr>`)
	for _, h := range head {
		d.out.WriteString(`<th>` + h + `</th>`)
	}
	d.out.WriteString(`</tr></thead><tbody>`)
	for _, r := range rows {
		d.out.WriteString(`<tr>`)
		for _, c := range r {
			d.out.WriteString(`<td>` + c + `</td>`)
		}
		d.out.WriteString(`</tr>`)
	}
	d.out.WriteString(`</tbody></table></div>`)
}

func firstChar(s string) string {
	if s == "" {
		return ""
	}
	return s[:1]
}

func refName(ref string) string { return ref[strings.LastIndex(ref, "/")+1:] }

var slugRe = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

func slug(s string) string { return slugRe.ReplaceAllString(s, "-") }

func esc(s string) string { return html.EscapeString(s) }

const openapiCSS = `.orna-openapi{margin:1.5em 0}
.orna-api-head{padding:20px 22px;border-radius:14px;background:#0f172a;color:#e2e8f0;margin-bottom:1em}
.orna-api-head code{background:rgba(255,255,255,.12);color:inherit}.orna-api-head a{color:#a5b4fc}
.orna-api-title{font-size:1.5em;font-weight:800}.orna-api-ver{font-size:.55em;vertical-align:middle;padding:2px 8px;border-radius:99px;background:#4f46e5;color:#fff}
.orna-api-servers{font-size:.9em;margin-top:.6em}.orna-api-desc>:first-child{margin-top:.3em}.orna-api-desc>:last-child{margin-bottom:.3em}
.orna-api-tag{font-size:1.3em;font-weight:800;margin:1.4em 0 .5em;padding-bottom:.3em;border-bottom:2px solid var(--border)}
.orna-api-op{--m:#2563eb;border:1px solid var(--border);border-left:5px solid var(--m);border-radius:12px;padding:14px 16px;margin:.8em 0;background:var(--surface);break-inside:avoid}
.orna-api-m-post{--m:#15803d}.orna-api-m-put{--m:#b45309}.orna-api-m-patch{--m:#0f766e}.orna-api-m-delete{--m:#dc2626}.orna-api-m-head,.orna-api-m-options,.orna-api-m-trace{--m:#475569}
.orna-api-line{display:flex;gap:10px;align-items:center;flex-wrap:wrap}
.orna-api-method{background:var(--m);color:#fff;font-weight:800;font-size:.78em;padding:3px 9px;border-radius:6px;letter-spacing:.04em}
.orna-api-path{font-size:1em;background:none;padding:0;font-weight:600}.orna-api-sum{color:var(--muted)}
.orna-api-deprecated .orna-api-path{text-decoration:line-through}
.orna-api-sub{font-weight:700;font-size:.85em;text-transform:uppercase;letter-spacing:.05em;color:var(--muted);margin:1em 0 .3em}
.orna-api-table{font-size:.88em;margin:.3em 0}.orna-api-table td>p{margin:0}.orna-api-table small{color:var(--muted)}
.orna-api-code{font-weight:700;padding:1px 7px;border-radius:5px;background:var(--surface-2)}.orna-api-code.c2{background:#dcfce7;color:#166534}
.orna-api-code.c4{background:#fef3c7;color:#92400e}.orna-api-code.c5{background:#fee2e2;color:#991b1b}
.orna-api-schema{border:1px solid var(--border);border-radius:12px;padding:12px 16px;margin:.8em 0;background:var(--surface);break-inside:avoid}
.orna-api-keep{break-inside:avoid}.orna-api-schema-name{font-weight:800;font-family:ui-monospace,monospace}`
