// Package fences holds the built-in fenced-block renderers, one file per
// language: ```csv, ```excel, ```openapi. Each registers itself with
// core.RegisterFence in init. Add one: create a new file here.
package fences

import (
	"fmt"
	"html"
	"strings"

	"github.com/ornadoc/ornadoc/core"
)

// tableOptions are the non-CSS attributes every table fence accepts.
var tableOptions = []string{"title", "search", "sort"}

// maxTableCells caps rows x columns, counting the empty cells that pad short
// rows, so a small file cannot expand into gigabytes of HTML.
const maxTableCells = 1_000_000

// renderTable renders rows (first row = header) as a table that the page
// script makes sortable and searchable. Without JS it is a plain table.
func renderTable(ctx *core.Context, b *core.Block, rows [][]string) (string, error) {
	rows = dropEmpty(rows)
	if len(rows) == 0 {
		return "", fmt.Errorf("table has no rows")
	}
	style, err := b.Style()
	if err != nil {
		return "", err
	}
	width := 0
	for _, r := range rows {
		width = max(width, len(r))
	}
	if len(rows)*width > maxTableCells {
		return "", fmt.Errorf("table too large: %d rows x %d columns (limit %d cells)", len(rows), width, maxTableCells)
	}
	sortable := b.Attrs["sort"] != "false"
	var out strings.Builder
	out.WriteString(`<div class="orna-table"` + style + `><div class="orna-table-bar">`)
	if t := ctx.Vars(b.Attrs["title"]); t != "" {
		out.WriteString(`<span class="orna-title">` + html.EscapeString(t) + `</span>`)
	}
	if b.Attrs["search"] != "false" {
		out.WriteString(`<input type="search" class="orna-table-search" placeholder="Search..." aria-label="Search table">`)
	}
	out.WriteString(`</div><div class="orna-table-scroll"><table><thead><tr>`)
	for c := range width {
		label := html.EscapeString(cell(rows[0], c))
		if sortable {
			label = `<button type="button" class="orna-sort">` + label + `</button>`
		}
		out.WriteString(`<th scope="col">` + label + `</th>`)
	}
	out.WriteString(`</tr></thead><tbody>`)
	for _, r := range rows[1:] {
		out.WriteString(`<tr>`)
		for c := range width {
			out.WriteString(`<td>` + html.EscapeString(cell(r, c)) + `</td>`)
		}
		out.WriteString(`</tr>`)
	}
	fmt.Fprintf(&out, `</tbody></table></div><div class="orna-table-count">%d rows</div></div>`, len(rows)-1)
	return out.String(), nil
}

func cell(r []string, i int) string {
	if i < len(r) {
		return strings.TrimSpace(r[i])
	}
	return ""
}

func dropEmpty(rows [][]string) [][]string {
	var out [][]string
	for _, r := range rows {
		if strings.TrimSpace(strings.Join(r, "")) != "" {
			out = append(out, r)
		}
	}
	return out
}

const tableCSS = `.orna-table{margin:1.2em 0;border:1px solid var(--border);border-radius:12px;background:var(--surface);overflow:hidden;break-inside:auto}
.orna-table-bar{display:flex;gap:12px;align-items:center;justify-content:space-between;padding:10px 12px;border-bottom:1px solid var(--border)}
.orna-table-bar:empty{display:none}.orna-table-bar .orna-title{font-weight:700}
.orna-table-search{flex:0 1 260px;margin-left:auto;padding:7px 10px;border:1px solid var(--border);border-radius:8px;font:inherit;font-size:.9em;background:var(--page-bg);color:var(--text)}
.orna-table-scroll{overflow:auto;max-height:520px}.orna-table table{margin:0;border:0;font-size:.92em}
.orna-table th{position:sticky;top:0;background:var(--surface-2);padding:0;border-width:0 0 1px}
.orna-table td{border-width:0 0 1px}.orna-table tbody tr:nth-child(even){background:rgba(127,127,127,.04)}
.orna-table th>button,.orna-table th:not(:has(button)){display:block;width:100%;padding:8px 12px;font:inherit;font-weight:700;text-align:left;background:none;border:0;cursor:pointer;color:inherit}
.orna-table th>button::after{content:" \2195";opacity:.35}.orna-table th[aria-sort=ascending]>button::after{content:" \2191";opacity:1}
.orna-table th[aria-sort=descending]>button::after{content:" \2193";opacity:1}
.orna-table-count{padding:6px 12px;font-size:.8em;color:var(--muted)}
@media print{.orna-table-search{display:none}.orna-table-scroll{max-height:none;overflow:visible}.orna-table th>button::after{content:""}}`

// tableJS makes every .orna-table sortable (numbers sort numerically) and searchable.
const tableJS = `document.querySelectorAll(".orna-table").forEach(function(box){
var tbody=box.querySelector("tbody"),rows=[].slice.call(tbody.rows),input=box.querySelector(".orna-table-search"),count=box.querySelector(".orna-table-count");
function txt(r,i){return r.cells[i]?r.cells[i].textContent.trim():""}
function clean(s){return s.replace(/[\s$€£%]/g,"")}
function num(s,eu){s=clean(s);s=eu?s.replace(/\./g,"").replace(",","."):s.replace(/,/g,"");return s!==""&&isFinite(s)?parseFloat(s):NaN}
function filter(){var q=input?input.value.toLowerCase():"",n=0;
rows.forEach(function(r){var ok=r.textContent.toLowerCase().indexOf(q)>=0;r.hidden=!ok;if(ok)n++});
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
