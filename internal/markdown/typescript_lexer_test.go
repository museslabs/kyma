package markdown

import (
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

var typeScriptLanguages = []string{"ts", "typescript", "TS", "tsx", "TSX", "mts", "cts", "index.ts", "App.tsx"}

func TestTypeScriptLexer_TypeArgumentsAreNotTags(t *testing.T) {
	tests := map[string]string{
		"type argument":   "const xs: Array<string> = [];",
		"type parameter":  "function id<T>(x: T): T { return x; }",
		"constructor":     "const m = new Map<string, number>();",
		"comparisons":     "for (let i = 0; i<n; i++) { x = a<b && c>d; y = a<b ? 1 : 2; }",
		"type-level code": "type TupleOf<L extends number, T, Acc extends T[] = []> =\n  Acc[\"length\"] extends L ? Acc : TupleOf<L, T, [...Acc, T]>;",
	}
	for name, code := range tests {
		for _, language := range typeScriptLanguages {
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

func TestTypeScriptLexer_KeepsJSXTags(t *testing.T) {
	for _, language := range typeScriptLanguages {
		tokens, err := chroma.Tokenise(lexers.Get(language), nil, `const el = <div className="x">hi</div>;`)
		if err != nil {
			t.Fatalf("%s: Tokenise() failed: %v", language, err)
		}
		tags := 0
		for _, token := range tokens {
			if token.Type == chroma.Error {
				t.Errorf("%s: %q lexed as an error", language, token.Value)
			}
			if token.Type == chroma.NameTag && token.Value == "div" {
				tags++
			}
		}
		if tags != 2 {
			t.Errorf("%s: lexed %d of the 2 div tags as tags: %v", language, tags, tokens)
		}
	}
}

// glamour draws a plain fence and kyma draws one with a line range. Both look
// the lexer up by language, so both must get the fixed one.
func TestRenderer_TypeScriptFencesHaveNoErrors(t *testing.T) {
	r, err := NewRenderer("dark")
	if err != nil {
		t.Fatalf("could not construct receiver type: %v", err)
	}
	for _, fence := range []string{"```ts", "```ts{1}", "```tsx", "```tsx{1}"} {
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
