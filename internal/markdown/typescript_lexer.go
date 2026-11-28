package markdown

import (
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// chroma's TypeScript lexer is also its TSX lexer, so it reads every generic,
// as in Array<string> or new Map<string, number>(), as a JSX tag, and marks
// what a tag can't hold, such as the && in a<b && c>d, as errors. init
// registers the same rules without JSX for TypeScript's names and files, and
// the original rules as TSX, so code blocks highlight the same whether kyma or
// glamour draws them. If chroma's lexer isn't built the way this expects, or
// once chroma gives TSX a lexer of its own, chroma's lexers are left as they
// are.
func init() {
	base, ok := lexers.Get("typescript").(*chroma.RegexLexer)
	if !ok {
		return
	}
	rules, err := base.Rules()
	if err != nil {
		return
	}
	if _, ok := rules["jsx"]; !ok {
		return
	}

	ts := *base.Config()
	ts.Aliases = []string{"ts", "typescript"}
	ts.Filenames = []string{"*.ts", "*.mts", "*.cts"}
	tsLexer := chroma.MustNewLexer(&ts, func() chroma.Rules {
		// An empty state leaves nothing for root and tag to include.
		return rules.Merge(chroma.Rules{"jsx": {}})
	})

	tsx := *base.Config()
	tsx.Name = "TSX"
	tsx.Aliases = []string{"tsx"}
	tsx.Filenames = []string{"*.tsx"}
	tsx.MimeTypes = nil
	tsxLexer := chroma.MustNewLexer(&tsx, rules.Clone)

	// glamour fails the whole slide if a lexer doesn't compile.
	for _, lexer := range []chroma.Lexer{tsLexer, tsxLexer} {
		if _, err := chroma.Tokenise(lexer, nil, ""); err != nil {
			return
		}
	}
	lexers.Register(tsLexer)
	lexers.Register(tsxLexer)
}
