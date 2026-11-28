package markdown

import (
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

func TestTypeScriptLexer_GenericsAreNotTags(t *testing.T) {
	tests := map[string]string{
		"type argument":   "const xs: Array<string> = [];",
		"type parameter":  "function id<T>(x: T): T { return x; }",
		"constructor":     "const m = new Map<string, number>();",
		"type assertion":  "let v = <any>foo;",
		"comparisons":     "for (let i = 0; i<n; i++) { x = a<b && c>d; y = a<b ? 1 : 2; }",
		"type-level code": "type TupleOf<L extends number, T, Acc extends T[] = []> =\n  Acc[\"length\"] extends L ? Acc : TupleOf<L, T, [...Acc, T]>;",
	}
	for name, code := range tests {
		for _, language := range []string{"ts", "typescript", "TS", "mts", "cts", "index.ts"} {
			tokens, err := chroma.Tokenise(lexers.Get(language), nil, code)
			if err != nil {
				t.Fatalf("%s, %s: Tokenise() failed: %v", name, language, err)
			}
			for _, token := range tokens {
				switch token.Type {
				case chroma.Error, chroma.NameTag, chroma.NameAttribute:
					t.Errorf("%s, %s: %q lexed as %s", name, language, token.Value, token.Type)
				}
			}
		}
	}
}

func TestTypeScriptLexer_TSXKeepsTags(t *testing.T) {
	for _, language := range []string{"tsx", "TSX", "App.tsx"} {
		tokens, err := chroma.Tokenise(lexers.Get(language), nil, `const el = <div className="x" />;`)
		if err != nil {
			t.Fatalf("%s: Tokenise() failed: %v", language, err)
		}
		found := false
		for _, token := range tokens {
			if token.Type == chroma.NameTag && token.Value == "div" {
				found = true
			}
		}
		if !found {
			t.Errorf("%s did not lex <div> as a tag: %v", language, tokens)
		}
	}
}

// glamour draws a plain fence and kyma draws one with a line range. Both look
// the lexer up by language, so both must get the one without JSX.
func TestRenderer_TypeScriptFencesHaveNoErrors(t *testing.T) {
	r, err := NewRenderer("dark")
	if err != nil {
		t.Fatalf("could not construct receiver type: %v", err)
	}
	for _, fence := range []string{"```ts", "```ts{1}"} {
		got, err := r.Render(fence+"\ntype A<T extends U[] = []> = T;\n```\n", false, 80, 24)
		if err != nil {
			t.Fatalf("%s: Render() failed: %v", fence, err)
		}
		// The dark theme draws chroma's Error tokens on this background.
		if strings.Contains(got, "48;5;203") {
			t.Errorf("%s: error tokens in %q", fence, got)
		}
	}
}
