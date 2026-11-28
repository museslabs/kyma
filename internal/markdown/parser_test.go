package markdown

import "testing"

func TestMarkdownParser_Parse(t *testing.T) {
	tests := []struct {
		name string
		in   []byte
		want Node
	}{
		{
			name: "Basic single node",
			in:   []byte("# This is a string"),
			want: node(&MarkdownRootNode{}, &GlamourNode{Text: "# This is a string"}),
		},
		{
			name: "Text followed by image",
			in:   []byte("# This is a string\n![alt text](./image.png)"),
			want: node(
				&MarkdownRootNode{},
				&GlamourNode{Text: "# This is a string\n"},
				&ImageNode{Label: "alt text", Path: "./image.png"},
			),
		},
		{
			name: "Image in between text",
			in:   []byte("# This is a string\n![alt text](./image.png)\n> Some other string"),
			want: node(
				&MarkdownRootNode{},
				&GlamourNode{Text: "# This is a string\n"},
				&ImageNode{Label: "alt text", Path: "./image.png"},
				&GlamourNode{Text: "\n> Some other string"},
			),
		},
		{
			name: "Try parse invalid image node",
			in:   []byte("# This is a string\n![not_an_image\n> Some other string"),
			want: node(
				&MarkdownRootNode{},
				&GlamourNode{Text: "# This is a string\n![not_an_image\n> Some other string"},
			),
		},
		{
			name: "Valid grid layout",
			in: []byte(`# This is a string
[grid]
[column]# Some other text[/column]

[column]
![image](./image.png)
[/column]

[column]
# Some other column stuff
[/column]
[/grid]

> And another string`),
			want: node(
				&MarkdownRootNode{},
				&GlamourNode{Text: "# This is a string\n"},
				node(
					&GridNode{},
					node(
						&GridRowNode{},
						node(&GridColumnNode{}, &GlamourNode{Text: "# Some other text"}),
						node(&GridColumnNode{}, &ImageNode{Label: "image", Path: "./image.png"}),
						node(&GridColumnNode{}, &GlamourNode{Text: "# Some other column stuff"}),
					),
				),
				&GlamourNode{Text: "\n> And another string"},
			),
		},
		{
			name: "Highlighted code fence written inside a sentence",
			in:   []byte("Use `` ```js{1} `` to highlight.\n\n```js{1}\nconst a = 1\n```"),
			want: node(
				&MarkdownRootNode{},
				&GlamourNode{Text: "Use `` ```js{1} `` to highlight.\n\n"},
				&CodeBlockNode{Language: "js", Code: "const a = 1", Ranges: []CodeBlockLineRange{{Start: 1, End: 1}}, StartLine: 1},
			),
		},
		{
			name: "Fence written inside a sentence",
			in:   []byte("Use `` ```js{1} `` to highlight.\n\nUse `code` too.\n\n```go\nx\n```"),
			want: node(
				&MarkdownRootNode{},
				&GlamourNode{Text: "Use `` ```js{1} `` to highlight.\n\nUse `code` too.\n\n```go\nx\n```"},
			),
		},
		{
			name: "Highlighted code fence on a list marker line",
			in:   []byte("- ```go{1}\n  x := 1\n  ```\n- next\n\n```go{1}\ny\n```"),
			want: node(
				&MarkdownRootNode{},
				&GlamourNode{Text: "- ```go{1}\n  x := 1\n  ```\n- next\n\n```go{1}\ny\n```"},
			),
		},
		{
			name: "Highlighted code fence after text on its line",
			in:   []byte("**Note** ```go{1}\nx\n```\n\nafter\n\n```go{1}\ny\n```"),
			want: node(
				&MarkdownRootNode{},
				&GlamourNode{Text: "**Note** ```go{1}\nx\n```\n\nafter\n\n```go{1}\ny\n```"},
			),
		},
		{
			name: "Highlighted code fence in a blockquote",
			in:   []byte("> ```go{1}\n> x\n> ```\n\n```go{1}\ny\n```"),
			want: node(
				&MarkdownRootNode{},
				&GlamourNode{Text: "> ```go{1}\n> x\n> ```\n\n"},
				&CodeBlockNode{Language: "go", Code: "y", Ranges: []CodeBlockLineRange{{Start: 1, End: 1}}, StartLine: 1},
			),
		},
		{
			name: "Highlighted code block in a list item",
			in:   []byte("1. Install\n   ```sh{1}\n   echo `date`\n   ```\n2. Run\n\n```go{1}\nmain()\n```"),
			want: node(
				&MarkdownRootNode{},
				&GlamourNode{Text: "1. Install\n   "},
				&CodeBlockNode{Language: "sh", Code: "   echo `date`", Ranges: []CodeBlockLineRange{{Start: 1, End: 1}}, StartLine: 1},
				&GlamourNode{Text: "\n2. Run\n\n"},
				&CodeBlockNode{Language: "go", Code: "main()", Ranges: []CodeBlockLineRange{{Start: 1, End: 1}}, StartLine: 1},
			),
		},
		{
			name: "Highlighted code block in a nested list item",
			in:   []byte("- a\n  - b\n    ```go{1}\n    x := 1\n    ```\n- c"),
			want: node(
				&MarkdownRootNode{},
				&GlamourNode{Text: "- a\n  - b\n    "},
				&CodeBlockNode{Language: "go", Code: "    x := 1", Ranges: []CodeBlockLineRange{{Start: 1, End: 1}}, StartLine: 1},
				&GlamourNode{Text: "\n- c"},
			),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := NewMarkdownParser()
			p.Register(Prioritized[Parser](NewImageParser(), 1))
			p.Register(Prioritized[Parser](NewCodeBlockParser(), 1))
			p.Register(Prioritized[Parser](NewGridParser(), 1))
			p.Register(Prioritized[Parser](NewGridRowParser(), 2))
			p.Register(Prioritized[Parser](NewGridColumnParser(), 3))

			got := p.Parse(tt.in)
			if Dump(got) != Dump(tt.want) {
				t.Errorf("Parse() got:\n%s\nwant:\n%s", Dump(got), Dump(tt.want))
			}
		})
	}
}
