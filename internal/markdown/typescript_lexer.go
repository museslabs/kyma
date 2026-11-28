package markdown

import (
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// chroma v2's TypeScript lexer opens a JSX tag at every "<" followed by a name,
// so the type arguments in new Map<string, number>() come out as tags and the
// && in a<b && c>d as errors. This backports chroma v3's fix
// (alecthomas/chroma#1534): a tag can't open right after a name.
func init() {
	base, ok := lexers.Get("typescript").(*chroma.RegexLexer)
	if !ok {
		return
	}
	rules, err := base.Rules()
	if err != nil {
		return
	}
	rules = rules.Clone()
	for i, rule := range rules["jsx"] {
		if rule.Pattern == `(<)([\w\.]+)` {
			rules["jsx"][i].Pattern = `(?<![\w$])(<)([\w\.]+)`
		}
	}
	lexers.Register(chroma.MustNewLexer(base.Config(), func() chroma.Rules { return rules }))
}
