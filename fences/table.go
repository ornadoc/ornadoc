// Package fences holds the built-in fenced-block renderers, one file per
// language: ```csv, ```excel, ```openapi. Each registers itself with
// core.RegisterFence in init. Add one: create a new file here.
package fences

import (
	"fmt"
	"html"
	"maps"
	"strings"

	"github.com/ornadoc/ornadoc/core"
	"github.com/ornadoc/ornadoc/data"
)

// tableOptions are the non-CSS attributes every table fence accepts.
var tableOptions = []string{"title", "search", "sort", "src", "where", "columns", "group", "subtotal", "total", "format", "highlight"}

// renderTable renders a table that the page script makes sortable and
// searchable. Without JS it is a plain table.
func renderTable(ctx *core.Context, b *core.Block, t data.Table) (string, error) {
	if len(t.Header) == 0 {
		return "", fmt.Errorf("table has no rows")
	}
	attrs := maps.Clone(b.Attrs)
	attrs["where"] = ctx.Numbers(attrs["where"])
	v, err := newView(t, attrs)
	if err != nil {
		return "", err
	}
	style, err := b.Style()
	if err != nil {
		return "", err
	}
	// Sorting or filtering would take rows away from their subtotal.
	sortable, searchable := attrs["sort"] != "false" && !v.subtotal, attrs["search"] != "false" && !v.subtotal
	var out strings.Builder
	out.WriteString(`<div class="orna-table"` + style + `><div class="orna-table-bar">`)
	if t := ctx.Vars(attrs["title"]); t != "" {
		out.WriteString(`<span class="orna-title">` + html.EscapeString(t) + `</span>`)
	}
	if searchable {
		out.WriteString(`<input type="search" class="orna-table-search" placeholder="Search..." aria-label="Search table">`)
	}
	out.WriteString(`</div><div class="orna-table-scroll"><table><thead><tr>`)
	for c, name := range v.header {
		label, class := html.EscapeString(name), ""
		if sortable {
			label = `<button type="button" class="orna-sort">` + label + `</button>`
		}
		if v.numeric[c] {
			class = ` class="orna-num"`
		}
		out.WriteString(`<th scope="col"` + class + `>` + label + `</th>`)
	}
	out.WriteString(`</tr></thead><tbody>`)
	count := 0
	for _, r := range v.rows {
		if r.subtotal {
			v.writeRow(&out, r.cells, ` class="orna-subtotal"`)
			continue
		}
		v.writeRow(&out, r.cells, "")
		count++
	}
	out.WriteString(`</tbody>`)
	if v.total != nil {
		out.WriteString(`<tfoot>`)
		v.writeRow(&out, v.total, "")
		out.WriteString(`</tfoot>`)
	}
	fmt.Fprintf(&out, `</table></div><div class="orna-table-count">%d rows</div></div>`, count)
	return out.String(), nil
}

const tableCSS = `.orna-table{margin:1.2em 0;border:1px solid var(--border);border-radius:12px;background:var(--surface);overflow:hidden;break-inside:auto}
.orna-table-bar{display:flex;gap:12px;align-items:center;justify-content:space-between;padding:10px 12px;border-bottom:1px solid var(--border)}
.orna-table-bar:empty{display:none}.orna-table-bar .orna-title{font-weight:700}
.orna-table-search{flex:0 1 260px;margin-left:auto;padding:7px 10px;border:1px solid var(--border);border-radius:8px;font:inherit;font-size:.9em;background:var(--page-bg);color:var(--text)}
.orna-table-scroll{overflow:auto;max-height:520px}.orna-table table{margin:0;border:0;font-size:.92em}
.orna-table th{position:sticky;top:0;background:var(--surface-2);padding:0;border-width:0 0 1px}
.orna-table td{border-width:0 0 1px}.orna-table tbody tr:nth-child(even){background:rgba(127,127,127,.04)}
.orna-table th:not(:has(button)){padding:8px 12px}.orna-table th>button{display:block;width:100%;padding:8px 12px;font:inherit;font-weight:700;text-align:left;background:none;border:0;cursor:pointer;color:inherit}
.orna-table th>button::after{content:" \2195";opacity:.35}.orna-table th[aria-sort=ascending]>button::after{content:" \2191";opacity:1}
.orna-table th[aria-sort=descending]>button::after{content:" \2193";opacity:1}
.orna-table .orna-num{text-align:right;font-variant-numeric:tabular-nums}.orna-table th.orna-num>button{text-align:right}
.orna-table .orna-subtotal td,.orna-table tfoot td{font-weight:700;background:var(--surface-2)}.orna-table tfoot td{border-top:2px solid var(--border);position:sticky;bottom:0}
.orna-table-count{padding:6px 12px;font-size:.8em;color:var(--muted)}
@media print{.orna-table tfoot{display:table-row-group}.orna-table tfoot td{position:static}.orna-table-search{display:none}.orna-table-scroll{max-height:none;overflow:visible}.orna-table th>button::after{content:""}}`

// tableJS makes every .orna-table sortable (numbers sort numerically) and searchable.
const tableJS = `document.querySelectorAll(".orna-table").forEach(function(box){
var tbody=box.querySelector("tbody"),rows=[].slice.call(tbody.rows),input=box.querySelector(".orna-table-search"),count=box.querySelector(".orna-table-count"),foot=box.querySelector("tfoot");
function txt(r,i){var c=r.cells[i];return c?c.dataset.v||c.textContent.trim():""}
function clean(s){return s.replace(/[\s$€£%]/g,"")}
function num(s,eu){s=clean(s);s=eu?s.replace(/\./g,"").replace(",","."):s.replace(/,/g,"");return s!==""&&isFinite(s)?parseFloat(s):NaN}
function filter(){var q=input?input.value.toLowerCase():"",n=0;
rows.forEach(function(r){var ok=r.textContent.toLowerCase().indexOf(q)>=0;r.hidden=!ok;if(ok)n++});
if(foot)foot.hidden=!!q;
count.textContent=q?n+" of "+rows.length+" rows":rows.length+" rows"}
if(input)input.addEventListener("input",filter);
box.querySelectorAll("th").forEach(function(th,i){var b=th.querySelector("button");if(!b)return;
b.addEventListener("click",function(){var dir=th.getAttribute("aria-sort")==="ascending"?-1:1;
box.querySelectorAll("th").forEach(function(h){h.removeAttribute("aria-sort")});
th.setAttribute("aria-sort",dir>0?"ascending":"descending");
// 2,5 or 1.234,56 anywhere in the column: its commas are decimal commas.
var eu=rows.some(function(r){return /^[-+]?[\d.]*,(\d{1,2}|\d{4,})$|\.\d{3},\d+$/.test(clean(txt(r,i)))});
var numeric=rows.every(function(r){var v=txt(r,i);return v===""||!isNaN(num(v,eu))});
rows.sort(function(a,c){var x=txt(a,i),y=txt(c,i);
return dir*(numeric?(num(x,eu)||0)-(num(y,eu)||0):x.localeCompare(y,undefined,{numeric:true,sensitivity:"base"}))});
rows.forEach(function(r){tbody.appendChild(r)})})})});`
