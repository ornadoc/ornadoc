package core

import (
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// The lexer for Markdown and what Ornadoc adds to it. It replaces chroma's
// Markdown lexer, which gives a heading and its # marks one color.
var _ = lexers.Register(chroma.MustNewLexer(&chroma.Config{
	Name:      "markdown",
	Aliases:   []string{"md", "mkd", "orna", "ornadoc"},
	Filenames: []string{"*.md", "*.mkd", "*.markdown", "*.orna"},
	MimeTypes: []string{"text/x-markdown"},
}, ornaRules))

func ornaRules() chroma.Rules {
	attrs := chroma.UsingSelf("attrs")
	return chroma.Rules{
		"root": {
			{Pattern: `\A---\n[\w\W]*?^---$`, Type: chroma.Using("yaml")},
			// An open fence runs to the end, as in Markdown.
			{Pattern: "^([ \\t]*)(`{3,}(?=[^`\\n]*$)|~{3,})([ \\t]*)([\\w+#.-]*)(.*\\n?)([\\w\\W]*?)(^[ \\t]*\\2[`~]*[ \\t]*$|\\z)", Type: chroma.EmitterFunc(emitFence)},
			chroma.Include("text"),
		},
		// Unclosed marks stop at the next one: scanning on to the line's end from each is slow.
		"text": {
			{Pattern: `<!--[\w\W]*?(?:-->|\z)`, Type: chroma.CommentMultiline},
			{Pattern: `^(#)([ \t].*)`, Type: chroma.ByGroups(chroma.Keyword, chroma.GenericHeading)},
			{Pattern: `^(#{2,6})([ \t].*)`, Type: chroma.ByGroups(chroma.Keyword, chroma.GenericSubheading)},
			{Pattern: `^([ \t]*)(:{3,})([ \t]*)([A-Za-z][\w-]*)(.*)`, Type: chroma.ByGroups(chroma.Text, chroma.Keyword, chroma.Text, chroma.NameTag, attrs)},
			{Pattern: `^([ \t]*)(:{3,})([ \t]*)$`, Type: chroma.ByGroups(chroma.Text, chroma.Keyword, chroma.Text)},
			{Pattern: `^([ \t]*)([-*+]|\d+[.)])([ \t]+)(\[[ xX]\](?=[ \t]))?`, Type: chroma.ByGroups(chroma.Text, chroma.Keyword, chroma.Text, chroma.Keyword)},
			{Pattern: `^([ \t]*>)(.*)`, Type: chroma.ByGroups(chroma.Keyword, chroma.GenericEmph)},
			{Pattern: `\\.`, Type: chroma.Text},
			{Pattern: "`[^`\\n]+`", Type: chroma.LiteralStringBacktick},
			{Pattern: `\{\{[^{}\n]*\}\}`, Type: chroma.NameEntity},
			{Pattern: `(:[a-z][a-z0-9-]*)(\[[^\[\]\n]*\])(\{)([^{}\n]*)(\})`, Type: chroma.ByGroups(chroma.NameTag, chroma.Text, chroma.Text, attrs, chroma.Text)},
			{Pattern: `(:[a-z][a-z0-9-]*)(\[[^\[\]\n]*\])`, Type: chroma.ByGroups(chroma.NameTag, chroma.Text)},
			{Pattern: `(!?\[)([^\[\]\n]+)(\]\()([^()\n]+)(\))`, Type: chroma.ByGroups(chroma.Text, chroma.NameTag, chroma.Text, chroma.LiteralString, chroma.Text)},
			{Pattern: `(\*\*|__)(?=\S).+?\1`, Type: chroma.GenericStrong},
			{Pattern: `\*[^\s*](?:[^*\n]*[^\s*])?\*(?!\w)|_[^\s_](?:[^_\n]*[^\s_])?_(?!\w)`, Type: chroma.GenericEmph},
			{Pattern: `~~[^~\n]+~~`, Type: chroma.GenericDeleted},
			{Pattern: `[@#][\w/:]+`, Type: chroma.NameEntity},
			{Pattern: "\\w+|`+|.|\\n", Type: chroma.Text},
		},
		// The options after a block, element or fence name.
		"attrs": {
			{Pattern: `([\w-]+)([ \t]*[:=][ \t]*)("[^"\n]*"?|'[^'\n]*'?|\S+)`, Type: chroma.ByGroups(chroma.NameProperty, chroma.Text, chroma.LiteralString)},
			{Pattern: `"[^"\n]*"?`, Type: chroma.LiteralString},
			{Pattern: `[\w-]+|.|\n`, Type: chroma.Text},
		},
	}
}

// emitFence colors a fence inside the code: its opening line, its body in its
// own language and its closing line.
func emitFence(groups []string, state *chroma.LexerState) chroma.Iterator {
	indent, marks, space, lang, rest, body, end := groups[1], groups[2], groups[3], groups[4], groups[5], groups[6], groups[7]
	emit := func(e chroma.Emitter, text string) chroma.Iterator { return e.Emit([]string{text}, state) }
	var code chroma.Emitter = chroma.Text
	if lang != "" && isKnownLang(lang) {
		lexer := lexers.Get(lang)
		code = chroma.UsingLexer(lexer)
		if lexer.Config().Name == state.Lexer.Config().Name {
			// shortcut: fences in a Markdown fence get no colors of their own, or deep nesting takes cubic time; add a depth limit if someone needs them.
			code = chroma.UsingSelf("text")
		}
	}
	return chroma.Concaterator(emit(chroma.Text, indent), emit(chroma.Keyword, marks), emit(chroma.Text, space), emit(chroma.NameTag, lang),
		emit(chroma.UsingSelf("attrs"), rest), emit(code, body), emit(chroma.Keyword, end))
}
