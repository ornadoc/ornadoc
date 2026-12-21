package blocks

import (
	"fmt"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/ornadoc/ornadoc/core"
)

// ::: pages        (or ::: pages 3 per-page:10 sort:desc)
// A card linking to every page in this document's folder, made when the page
// renders: add a file and it gets a card. The card shows the page's front
// matter card: image, card: icon (emoji name or emoji), title (else its first
// # heading, else the file name) and card: description (else seo: description). per-page splits the cards into pages
// with a pager (all cards show in print and without JavaScript). sort:asc
// (default) or sort:desc orders the cards by file name; start file names with
// a date (2026-12-20-post.orna) and sort:desc puts the newest first.
// Partials (_x.orna), hidden files and index pages are left out, and draft: true
// pages too when the site is built.
// shortcut: the page does not know its own file name, so a non-index page using this lists itself; pass the file name through Options if that matters.
func init() {
	core.Register("pages", core.Directive{Void: true, Render: renderPages, Options: []string{"per-page", "sort"},
		CSS: `a.orna-card{display:block;color:inherit;text-decoration:none;overflow:hidden;transition:box-shadow .15s,transform .15s}
a.orna-card:hover{box-shadow:0 6px 18px rgba(0,0,0,.12);transform:translateY(-2px)}
a.orna-card:focus-visible{outline:2px solid var(--accent);outline-offset:2px}
a.orna-card>p{margin:0;color:var(--muted)}
.orna-card-image{display:block;width:calc(100% + 40px);max-width:none;margin:-20px -20px 14px;aspect-ratio:16/9;object-fit:cover}
.orna-card-icon{font-size:2em;line-height:1;margin-bottom:.3em}
.orna-grid>[hidden]{display:none}
.orna-pager{display:flex;flex-wrap:wrap;justify-content:center;gap:6px;margin:-.4em 0 1.2em}
.orna-pager button{font:inherit;min-width:2.4em;padding:6px 10px;border:1px solid var(--border);border-radius:9px;background:var(--surface);color:inherit;cursor:pointer}
.orna-pager button[aria-current]{background:var(--accent);border-color:var(--accent);color:var(--on-accent)}
.orna-pager button:disabled:not([aria-current]){opacity:.4;cursor:default}
@media print{.orna-grid>[hidden]{display:block}.orna-pager{display:none}}`,
		JS: `document.querySelectorAll(".orna-grid[data-per-page]").forEach(function(g){var n=+g.dataset.perPage,cards=[].slice.call(g.children),pages=Math.ceil(cards.length/n);if(pages<2)return;
var nav=document.createElement("nav");nav.className="orna-pager";nav.setAttribute("aria-label","Pages");g.after(nav);
function show(p,scroll){cards.forEach(function(c,i){c.hidden=i<p*n||i>=(p+1)*n});nav.textContent="";
function btn(label,to,name){var b=document.createElement("button");b.type="button";b.textContent=label;if(name)b.setAttribute("aria-label",name);
if(to===p&&label===String(p+1))b.setAttribute("aria-current","page");b.disabled=to<0||to>=pages||to===p;
b.onclick=function(){show(to,true)};nav.appendChild(b)}
btn("\u2039",p-1,"Previous page");for(var i=0;i<pages;i++)btn(String(i+1),i,"Page "+(i+1));btn("\u203a",p+1,"Next page");
if(scroll)g.scrollIntoView({block:"start",behavior:"smooth"})}show(0)})`})
}

func renderPages(ctx *core.Context, b *core.Block) (string, error) {
	if ctx.Dir() == "" {
		return "", fmt.Errorf("::: pages needs a document file (not stdin)")
	}
	perPage := 0
	if v := b.Attrs["per-page"]; v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 1000 {
			return "", fmt.Errorf("per-page must be 1-1000, got %q", v)
		}
		perPage = n
	}
	entries, err := os.ReadDir(ctx.Dir()) // sorted by file name
	if err != nil {
		return "", err
	}
	switch b.Attrs["sort"] {
	case "", "asc":
	case "desc":
		slices.Reverse(entries)
	default:
		return "", fmt.Errorf("sort must be asc or desc, got %q", b.Attrs["sort"])
	}
	var cards strings.Builder
	for _, e := range entries {
		name := e.Name()
		ext := strings.ToLower(filepath.Ext(name))
		stem := strings.TrimSuffix(name, filepath.Ext(name))
		if e.IsDir() || ext != ".orna" && ext != ".md" || strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".") || strings.EqualFold(stem, "index") {
			continue
		}
		src, err := ctx.ReadFile(name) // keeps the root, symlink and hidden-file checks
		if err != nil {
			return "", err
		}
		card, err := pageCard(ctx, name, stem, string(src))
		if err != nil {
			return "", fmt.Errorf("%s: %w", name, err)
		}
		cards.WriteString(card)
	}
	ctx.Use("::grid")
	ctx.Use("::card")
	grid, err := renderGrid(ctx, b)
	if err != nil {
		return "", err
	}
	if perPage > 0 {
		grid = strings.Replace(grid, `<div class="orna-grid"`, `<div class="orna-grid" data-per-page="`+strconv.Itoa(perPage)+`"`, 1)
	}
	return strings.Replace(grid, `</div>`, cards.String()+`</div>`, 1), nil
}

// pageCard renders one page's card from its front matter and first heading.
func pageCard(ctx *core.Context, name, stem, src string) (string, error) {
	meta, body, _ := core.SplitFrontMatter(strings.ReplaceAll(src, "\r\n", "\n"))
	if meta["draft"] == "true" && ctx.HideDrafts() {
		return "", nil
	}
	title := meta["title"]
	for _, l := range strings.Split(body, "\n") {
		if title != "" {
			break
		}
		if strings.HasPrefix(l, "# ") {
			title = strings.TrimSpace(l[2:])
		}
	}
	if title == "" {
		title = stem
	}
	desc := meta["card.description"]
	if desc == "" {
		desc = meta["seo.description"]
	}
	var out strings.Builder
	out.WriteString(`<a class="orna-card" href="./` + html.EscapeString(url.PathEscape(name)) + `">`)
	if img := meta["card.image"]; img != "" {
		if err := core.SafeLink(img, false); err != nil {
			return "", err
		}
		out.WriteString(`<img class="orna-card-image" src="` + html.EscapeString(img) + `" alt="" loading="lazy">`)
	}
	if icon := meta["card.icon"]; icon != "" {
		emoji, err := ctx.Markdown(":" + icon + ":")
		if err != nil {
			return "", err
		}
		emoji = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(emoji), "<p>"), "</p>"))
		if emoji == ":"+html.EscapeString(icon)+":" {
			emoji = html.EscapeString(icon) // not an emoji name: an emoji or short text as written
		}
		out.WriteString(`<div class="orna-card-icon" aria-hidden="true">` + emoji + `</div>`)
	}
	out.WriteString(`<div class="orna-title">` + html.EscapeString(title) + `</div>`)
	if desc != "" {
		out.WriteString(`<p>` + html.EscapeString(desc) + `</p>`)
	}
	out.WriteString(`</a>`)
	return out.String(), nil
}
