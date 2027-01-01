<p><a href="https://ornadoc.com"><img src="https://ornadoc.com/logo.svg" alt="Ornadoc" height="56"></a></p>

# Ornadoc

[![CI](https://github.com/ornadoc/ornadoc/actions/workflows/ci.yml/badge.svg)](https://github.com/ornadoc/ornadoc/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/ornadoc/ornadoc.svg)](https://pkg.go.dev/github.com/ornadoc/ornadoc)
[![Release](https://img.shields.io/github/v/release/ornadoc/ornadoc)](https://github.com/ornadoc/ornadoc/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Ornadoc is Markdown with page backgrounds, boxes, cards, grids, buttons, charts, sortable tables, diagrams and OpenAPI docs - rendered to standalone HTML, PDF, PowerPoint or Word by a small Go library and the `orna` CLI. Documentation: [ornadoc.com](https://ornadoc.com).

<table>
<tr><th width="50%">You write</th><th width="50%">You get</th></tr>
<tr>
<td valign="top">

````
---
title: Quarterly Report
theme:
  background-color: #f4f1ea
  accent: #6d28d9
---

::: section background:#4f46e5 color:white
# Quarterly Report 2026
Plain **Markdown** works everywhere.
:::

::: grid 2
::: card title:"Revenue"
**$1.2M** - up 24%
:::
::: card title:"Churn"
**2.1%**
:::
:::

::: chart bar title:"Revenue vs Costs"
labels: Q1, Q2, Q3, Q4
Revenue: 820, 940, 1100, 1200
Costs: 610, 650, 700, 720
:::
````

</td>
<td valign="top">
<img src=".github/example.png" alt="The rendered page: a purple title band, Revenue and Churn cards side by side, and a bar chart of revenue and costs per quarter" width="400">
</td>
</tr>
</table>

See [`examples/demo.orna`](examples/demo.orna) and its output, [as a web page](https://ornadoc.com/examples/demo/) and [as a PDF](examples/demo.pdf). The [`examples`](examples) folder also has documents a sales or product team writes: a [client proposal](examples/proposal.orna), a [product page](examples/product-page.orna), a [monthly sales review](examples/sales-review.orna) from CSV files and a [pitch deck](examples/pitch.orna).

- **Markdown first** - any `.md` file is a valid Ornadoc file (GFM tables, task lists and strikethrough included).
- **One new rule to learn** - blocks open with `::: name` and close with `:::`, and they nest. Styling uses CSS names: `background-color:#eef color:#000`.
- **Documents cannot inject HTML, CSS or JS** - raw HTML is removed and style values are validated, so untrusted documents are safe to render. Pages only carry the scripts of Ornadoc and of plugins you installed, and only for the blocks they use, such as sortable tables and math.
- **Charts without JavaScript** - charts render as inline SVG, so they work offline and in PDFs.
- **Animation** - `animate:fade|pop|bounce|pulse|draw` and more on any block, with `animate-duration`, `animate-delay` and `animate-repeat`. A line chart draws point by point; slides replay their animations, PDFs show the final state ([docs](https://ornadoc.com/docs/animation/), [example](examples/animations.orna)).
- **Plugins** - add your own blocks and themes to the `orna` CLI with a `plugin.yaml`, no Go needed ([how to write one](https://ornadoc.com/dev/plugins/)).
- **Modular** - every block (`blocks/`) and every property group (`props/`) is its own file that registers itself. To add one, drop in a new file.

## Install

On macOS and Linux:

```sh
curl -fsSL https://ornadoc.com/install.sh | sh
```

On Windows, in PowerShell:

```powershell
irm https://ornadoc.com/install.ps1 | iex
```

Run it again to update. To choose the folder or to uninstall, see [the FAQ](https://ornadoc.com/docs/faq/#uninstall).

Or download the binary for your system from the [releases page](https://github.com/ornadoc/ornadoc/releases) (Linux, macOS and Windows, on x86-64 and ARM), unpack it and put `orna` on your `PATH`. Or build it with Go 1.27+:

```sh
go install github.com/ornadoc/ornadoc/cmd/orna@latest
```

Check it with `orna version`. PDF and PowerPoint export, and the charts in Word files, use Chrome, Chromium or Edge. Ornadoc looks for them on `PATH` and in their usual install folders on macOS and Windows, or you can set `ORNA_CHROME=/path/to/chrome`. No browser, or want faster PDFs? `orna install-chrome` downloads `chrome-headless-shell`, a small Chrome from Google that starts about three times faster (over 100 MB).

## Usage

```sh
orna build doc.orna                 # -> doc.html
orna build doc.orna -o doc.pdf      # -> PDF
orna build doc.orna -o doc.docx     # -> Word, with text to edit
orna build deck.orna -o deck.pptx   # slide deck -> PowerPoint, exactly as the HTML
orna build site/ -o dist/           # a whole website
orna check docs/*.orna site/        # validate, exit 1 on any error (CI-friendly)
orna preview doc.orna               # live preview at http://127.0.0.1:4321, reloads on save
orna new report.orna -type report   # start from a template: doc, slides or report
orna config -o .ornarc              # shared settings file with every option and its default
orna plugin add ./my-plugin         # add blocks and themes from a plugin folder or git URL
orna install-chrome                 # download a small Chrome for PDF, PowerPoint and Word export
```

`orna build -` reads from stdin and writes HTML to stdout. Run `orna help` for every command and flag, or see the [CLI reference](https://ornadoc.com/docs/cli/).

`orna preview` starts on the first free port from 4321 to 4340, so several previews can run at once; set `ORNA_PREVIEW_PORTS=9000-9019` to use another range, or `-addr` to pick one. It also serves the document's folder, so relative images work. A page without a favicon gets one that shows its file type (`.md` or `.orna`), in the preview only. It reloads when any file in that folder changes; the page checks every 250 ms, or as often as `-interval 50ms` says. Hidden files, and files a symlink points to outside the folder, are never served, and requests are only accepted from localhost.

### Use it as a Go library

```sh
go get github.com/ornadoc/ornadoc
```

```go
package main

import (
	"log"
	"os"

	"github.com/ornadoc/ornadoc"
)

func main() {
	page, err := ornadoc.Render([]byte("# Hello\n\n::: box tip\nRendered by **Ornadoc**.\n:::\n"))
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("hello.html", page, 0o644); err != nil {
		log.Fatal(err)
	}
}
```

`Render` returns a complete HTML page. `RenderFile` reads a file and resolves its includes and images, `RenderWith` takes options, and `HTMLToPDF` prints a page to PDF. See the [package reference](https://pkg.go.dev/github.com/ornadoc/ornadoc).

### PowerPoint and Google Slides

`orna build deck.orna -o deck.pptx` exports a PowerPoint file whose slides look exactly like the HTML: each one is a sharp picture drawn with Chrome, at the deck's own size, with emoji, cards, charts, diagrams and math. Web links can be clicked, and the slide's text is the picture's description, for screen readers. Google Slides (File > Import slides, or open the file from Drive) and Keynote open it too. It takes a second or two per slide.

To change the text in PowerPoint, add `-editable`. The look is then simpler. Without Chrome you get this version too, with a warning:

| In Ornadoc | In PowerPoint, with `-editable` |
|----------|---------------|
| First `#` or `##` heading | The slide title (a `#` heading makes a centered title slide) |
| Paragraphs, lists, quotes, code | Editable text, with bold, italic, code and links kept |
| Tables, ```` ```csv ```` | Editable tables |
| `::: chart`, ```` ```mermaid ```` (with the [mermaid plugin](https://github.com/ornadoc/plugin-mermaid)) | Pictures, as in the deck |
| Local `.png`, `.jpg`, `.gif` images | Pictures |
| Theme, `background-color`, `color`, `accent`, `background-image` | Slide colors and background |
| Cards, boxes, grids | Their text, one after another |
| Math | Its source, as code text |

Charts and diagrams are drawn with Chrome. Without it, a chart becomes its data table and a diagram its source; the rest never needs Chrome. The look of cards is not kept. Excel and OpenAPI blocks, includes, SVG and remote images are left out, tables show their first 15 rows and 8 columns, and text that doesn't fit is made smaller.

### Word and Google Docs

`orna build doc.orna -o doc.docx` exports a Word file with text to edit. Google Docs, LibreOffice and Pages open it too. It keeps the content and a simpler look; for a file that looks exactly like the page, make a PDF.

| In Ornadoc | In Word |
|----------|---------------|
| Headings, paragraphs, lists, quotes, code, footnotes | Editable text, with Word's own heading styles and lists |
| Tables, ```` ```csv ````, ```` ```excel ```` | Editable tables, with all their rows |
| Boxes, cards, covers, blocks with a background | Shaded boxes, with text to edit |
| Grids, tabs | One block after another |
| `::: chart`, ```` ```mermaid ````, ```` ```qr ````, SVG images | Pictures |
| Local `.png`, `.jpg`, `.gif` images | Pictures |
| `::: toc`, links in the page | Links to the headings |
| `::: pagebreak`, the end of a `::: cover` | A new page |
| `pdf:` - `size`, `margin`, `header`, `footer` | Page size, margins, and header and footer text with page numbers |
| Math | Its source, as code text |

Pages are white in every theme; the accent color and the colors set on blocks stay. Charts, diagrams, QR codes and SVG images are drawn with Chrome. Without it, a chart becomes its labels and values, a diagram its source, a QR code its text and an SVG image its description, with a warning; the rest never needs Chrome. Images from the web become links. Menus, search boxes, animations, `custom.css` and Font Awesome icons are left out.

### Websites

`orna build <folder>` builds a static site:

- Every `.orna` and `.md` page becomes an `.html` page in the same subfolder. With `clean-urls: true` under `website:` in the `.ornarc`, `about.md` is written as `about/index.html` and linked as `about/`.
- A page can choose its own address with `permalink: /hello/` in its front matter. Two pages with the same address are a build error.
- Files starting with `_` are partials, for use with `::: include file:/_nav.orna`. They are not published.
- Other files, such as images and CSV, are copied as they are. Hidden files and symlinks are skipped.
- `::: search` adds a search box over every page, and `::: theme-toggle` a light/dark button.
- If any page fails, nothing is written, and every error is reported.
- Builds are incremental: the next build renders only the pages that changed, or whose includes, data files, links or settings did. `-rebuild-all` renders every page, and `incremental-build: false` under `build:` in the `.ornarc` turns this off.
- Images, fonts, styles and scripts of the site get `?v=` and a hash of their content in their address, so visitors see a changed file without a hard reload. `asset-hash: false` under `build:` turns this off, and a list such as `asset-hash: images, fonts` picks some of `images`, `fonts`, `css` and `js`.

The [Ornadoc website](https://ornadoc.com) is built this way. See [Websites](https://ornadoc.com/docs/sites/) and [Page addresses](https://ornadoc.com/docs/page-settings/#page-addresses).

## Documentation

The full documentation is at [ornadoc.com](https://ornadoc.com), itself written in Ornadoc:

- [Getting started](https://ornadoc.com/docs/getting-started/)
- [Page settings](https://ornadoc.com/docs/page-settings/) - front matter, `.ornarc`, themes, PDF pages, SEO
- [Blocks](https://ornadoc.com/docs/blocks/), [inline elements](https://ornadoc.com/docs/inline/) and [properties](https://ornadoc.com/docs/properties/)
- [Code, tables, diagrams and APIs](https://ornadoc.com/docs/fences/) and [chart data](https://ornadoc.com/docs/data/)
- [Extending](https://ornadoc.com/dev/extending/) with Go, or with [plugins](https://ornadoc.com/dev/plugins/)
- [Known limits](https://ornadoc.com/docs/limits/)

For editing, there is a [VS Code extension](https://ornadoc.com/vscode/) with a live preview, errors as you type and snippets.

## Contributing

Issues and pull requests are welcome - see [CONTRIBUTING.md](CONTRIBUTING.md). Run the linters, the tests and the example checks before you send a change:

```sh
make ci
```

CI runs the tests on Linux, exports a PDF with Chrome and builds the binaries. Pushing a tag like `v0.1.0` publishes them, with checksums, as a GitHub release.

## Security

Ornadoc is built to render untrusted documents, so please report vulnerabilities privately - see [SECURITY.md](SECURITY.md). Do not open a public issue.

## License

MIT - see [LICENSE](LICENSE).
