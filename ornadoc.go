// Package ornadoc renders Ornadoc documents: Markdown plus ::: blocks (boxes,
// cards, grids, sections with backgrounds, charts) into standalone HTML or PDF.
//
// The engine lives in core; built-ins live in blocks (::: blocks), fences
// (```csv, ```math...), inlines (:badge[..]), props (CSS-like properties)
// and themes. Importing ornadoc registers all built-ins.
package ornadoc

import (
	_ "github.com/ornadoc/ornadoc/blocks" // built-in blocks
	"github.com/ornadoc/ornadoc/core"
	_ "github.com/ornadoc/ornadoc/fences"  // csv, excel, math, openapi
	_ "github.com/ornadoc/ornadoc/inlines" // :badge[..], :kbd[..], :mark[..]...
	_ "github.com/ornadoc/ornadoc/props"   // built-in properties
	_ "github.com/ornadoc/ornadoc/themes"  // light, dark, sepia, ocean
)

// Extension types, re-exported from core.
type (
	Block     = core.Block
	Directive = core.Directive
	Context   = core.Context
	Property  = core.Property
	Theme     = core.Theme
	Options   = core.Options
	Result    = core.Result
)

// Render turns a full Ornadoc document (optional front matter + body) into a
// standalone HTML page. Plain Markdown is valid Ornadoc.
func Render(src []byte) ([]byte, error) { return core.Render(src) }

// RenderFile renders the document at path; blocks may read files from its
// folder (e.g. ```excel src=report.xlsx).
func RenderFile(path string) ([]byte, error) { return core.RenderFile(path) }

// RenderWith renders a document with explicit options (site builds, stdin with a base folder).
func RenderWith(src []byte, o Options) (*Result, error) { return core.RenderWith(src, o) }

// RenderBody renders Ornadoc source (without front matter) to an HTML fragment.
func RenderBody(src string) (string, error) { return core.RenderBody(src) }

// Register adds or replaces a ::: block.
func Register(name string, d Directive) { core.Register(name, d) }

// RegisterProperty adds or replaces a CSS-like block property.
func RegisterProperty(name string, p Property) { core.RegisterProperty(name, p) }

// RegisterFence adds or replaces a fenced-block handler, e.g. ```mylang.
func RegisterFence(lang string, d Directive) { core.RegisterFence(lang, d) }

// RegisterInline adds or replaces an inline element: :name[label]{attrs}.
func RegisterInline(name string, d Directive) { core.RegisterInline(name, d) }

// RegisterTheme adds or replaces a theme, selected with `theme: name`.
func RegisterTheme(name string, t Theme) { core.RegisterTheme(name, t) }

// CSSValue validates a user-supplied CSS value; use it in custom properties.
func CSSValue(v string) (string, error) { return core.CSSValue(v) }
