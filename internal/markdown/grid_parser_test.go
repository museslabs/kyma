package markdown

import "testing"

// gridParser builds a parser with the layout parsers registered, matching what
// [NewRenderer] sets up.
func gridParser() *MarkdownParser {
	m := NewMarkdownParser()
	m.Register(Prioritized[Parser](NewGridParser(), 1))
	m.Register(Prioritized[Parser](NewGridRowParser(), 2))
	m.Register(Prioritized[Parser](NewGridColumnParser(), 3))
	return m
}

func TestGridParser_Parse(t *testing.T) {
	tests := []struct {
		name string
		in   []byte
		want Node
	}{
		{
			name: "columns are wrapped in an implicit row",
			in:   []byte("[grid][column]Some text[/column][column]More text[/column][/grid]"),
			want: node(
				&MarkdownRootNode{},
				node(
					&GridNode{},
					node(
						&GridRowNode{},
						node(&GridColumnNode{}, &GlamourNode{Text: "Some text"}),
						node(&GridColumnNode{}, &GlamourNode{Text: "More text"}),
					),
				)),
		},
		{
			name: "nested grid",
			in: []byte(`[grid]
[col]Some text[/col]

[col]
[grid]
[col]Nested text[/col]
[col]Nested text 2[/col]
[/grid]
[/col]
[/grid]`),
			want: node(
				&MarkdownRootNode{},
				node(
					&GridNode{},
					node(
						&GridRowNode{},
						node(&GridColumnNode{}, &GlamourNode{Text: "Some text"}),
						node(&GridColumnNode{}, node(
							&GridNode{},
							node(
								&GridRowNode{},
								node(&GridColumnNode{}, &GlamourNode{Text: "Nested text"}),
								node(&GridColumnNode{}, &GlamourNode{Text: "Nested text 2"}),
							),
						)),
					),
				)),
		},
		{
			name: "explicit rows stack, gap carries over",
			in: []byte(`[grid gap=2]
[row]
[col span=2]master[/col]
[col]stack[/col]
[/row]
[row height=3]footer[/row]
[/grid]`),
			want: node(
				&MarkdownRootNode{},
				node(
					&GridNode{Box: Box{Gap: 2}},
					node(
						&GridRowNode{Box: Box{Gap: 2}},
						node(
							&GridColumnNode{Box: Box{Size: Size{SizeFraction, 2}}},
							&GlamourNode{Text: "master"},
						),
						node(&GridColumnNode{}, &GlamourNode{Text: "stack"}),
					),
					node(
						&GridRowNode{Box: Box{Size: Size{SizeCells, 3}, Gap: 2}},
						node(&GridColumnNode{}, &GlamourNode{Text: "footer"}),
					),
				)),
		},
		{
			name: "attributes",
			in: []byte(`[grid]
[col width=30% align=center valign=middle border=rounded border_color="#ff0000" pad="1 2"]
sidebar
[/col]
[/grid]`),
			want: node(
				&MarkdownRootNode{},
				node(
					&GridNode{},
					node(
						&GridRowNode{},
						node(
							&GridColumnNode{Box: Box{
								Size:        Size{SizePercent, 30},
								Align:       AlignCenter,
								VAlign:      AlignCenter,
								PadX:        2,
								PadY:        1,
								Border:      "rounded",
								BorderColor: "#ff0000",
							}},
							&GlamourNode{Text: "sidebar"},
						),
					),
				)),
		},
		{
			name: "loose content is kept in an implicit column",
			in: []byte(`[grid]
stray text
[col]in a column[/col]
[/grid]`),
			want: node(
				&MarkdownRootNode{},
				node(
					&GridNode{},
					node(
						&GridRowNode{},
						node(&GridColumnNode{}, &GlamourNode{Text: "stray text"}),
					),
					node(
						&GridRowNode{},
						node(&GridColumnNode{}, &GlamourNode{Text: "in a column"}),
					),
				)),
		},
		{
			name: "a foreign closing tag closes the column implicitly",
			in: []byte(`[grid]
[col]
content that must survive
[/grid]`),
			want: node(
				&MarkdownRootNode{},
				node(
					&GridNode{},
					node(
						&GridRowNode{},
						node(
							&GridColumnNode{},
							&GlamourNode{Text: "content that must survive"},
						),
					),
				)),
		},
		{
			name: "running out of input reports the unclosed tag",
			in: []byte(`[grid]
[col]
content that must survive`),
			want: node(
				&MarkdownRootNode{},
				node(
					&GridNode{},
					node(
						&GridRowNode{},
						node(
							&GridColumnNode{},
							&GlamourNode{Text: "content that must survive"},
							&ErrorNode{Message: "unclosed [col]"},
						),
					),
					&ErrorNode{Message: "unclosed [grid]"},
				)),
		},
		{
			name: "a closing tag after a comment",
			in:   []byte("[col]\n<!-- empty -->[/col]\n[col]b[/col]"),
			want: node(
				&MarkdownRootNode{},
				node(&GridColumnNode{}, &GlamourNode{Text: "<!-- empty -->"}),
				node(&GridColumnNode{}, &GlamourNode{Text: "b"}),
			),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := gridParser()

			got := m.Parse(tt.in)
			if Dump(got) != Dump(tt.want) {
				t.Errorf("Parse() got:\n%s\nwant:\n%s", Dump(got), Dump(tt.want))
			}
		})
	}
}

// TestGridParser_LeavesMarkdownAlone guards the rule that an opening tag has to
// open its line, so ordinary links and bracketed text are never swallowed.
func TestGridParser_LeavesMarkdownAlone(t *testing.T) {
	tests := []string{
		"See [the docs](https://kyma.ink) for more",
		"A [grid] in the middle of a sentence",
		"[text][ref] reference style links",
	}

	for _, in := range tests {
		t.Run(in, func(t *testing.T) {
			m := gridParser()

			got := m.Parse([]byte(in))
			want := node(&MarkdownRootNode{}, &GlamourNode{Text: in})

			if Dump(got) != Dump(want) {
				t.Errorf("Parse() got:\n%s\nwant:\n%s", Dump(got), Dump(want))
			}
		})
	}
}

// TestGridParser_IgnoresCodeFences is what makes the syntax documentable: a
// layout tag inside a fenced code block is shown, not acted on.
func TestGridParser_IgnoresCodeFences(t *testing.T) {
	in := "Here is the syntax:\n\n```markdown\n[grid]\n[col span=2]\nmaster\n[/col]\n[/grid]\n```\n\nand that is it"

	got := gridParser().Parse([]byte(in))
	want := node(&MarkdownRootNode{}, &GlamourNode{Text: in})

	if Dump(got) != Dump(want) {
		t.Errorf("Parse() got:\n%s\nwant:\n%s", Dump(got), Dump(want))
	}
}

// TestGridParser_FenceInsideColumn covers the same rule one level down, where
// the fence is part of a column's content.
func TestGridParser_FenceInsideColumn(t *testing.T) {
	in := "[col]\n```markdown\n[row]not a row[/row]\n```\n[/col]"

	got := gridParser().Parse([]byte(in))
	want := node(
		&MarkdownRootNode{},
		node(
			&GridColumnNode{},
			&GlamourNode{Text: "```markdown\n[row]not a row[/row]\n```"},
		),
	)

	if Dump(got) != Dump(want) {
		t.Errorf("Parse() got:\n%s\nwant:\n%s", Dump(got), Dump(want))
	}
}

// TestGridParser_IgnoresVerbatimBlocks extends the rule to every block markdown
// shows or hides verbatim: tilde fences, fences of four or more characters,
// fences nested in a list item and HTML comments.
func TestGridParser_IgnoresVerbatimBlocks(t *testing.T) {
	tests := []struct {
		name string
		in   string
	}{
		{
			name: "tilde fence",
			in:   "~~~markdown\n[grid]\n[col]\nx\n[/col]\n[/grid]\n~~~\n",
		},
		{
			name: "longer fence holding a shorter one",
			in:   "````markdown\n```\n[grid][col]x[/col][/grid]\n````\n",
		},
		{
			name: "fence in a list item, then a top level one",
			in:   "- step\n\n  ```sh\n  npm i\n  ```\n\n```markdown\n[grid][col]x[/col][/grid]\n```\n",
		},
		{
			name: "line indented past the fence does not close it",
			in:   "```markdown\n- step\n\n      ```\n[grid][col]x[/col][/grid]\n```\n",
		},
		{
			name: "line indented a tab past the fence does not close it",
			in:   "```markdown\n\t```\n[grid][col]x[/col][/grid]\n```\n",
		},
		{
			name: "indented fence holding a line indented four columns",
			in:   " ```\n    ```\n[grid][col]x[/col][/grid]\n```\n",
		},
		{
			name: "unterminated tilde fence",
			in:   "~~~\n[grid][col]x[/col][/grid]\n",
		},
		{
			name: "html comment",
			in:   "<!--\n[grid]\n[col]\nx\n[/col]\n[/grid]\n-->\n",
		},
		{
			name: "unterminated html comment",
			in:   "<!--\n[grid][col]x[/col][/grid]\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := gridParser().Parse([]byte(tt.in))
			want := node(&MarkdownRootNode{}, &GlamourNode{Text: tt.in})

			if Dump(got) != Dump(want) {
				t.Errorf("Parse() got:\n%s\nwant:\n%s", Dump(got), Dump(want))
			}
		})
	}
}

// TestGridParser_TagAfterVerbatimBlock checks that the blocks above end where
// markdown ends them, so the layout that follows is still laid out.
func TestGridParser_TagAfterVerbatimBlock(t *testing.T) {
	tests := []struct {
		name   string
		before string
	}{
		{name: "tilde fence", before: "~~~\n[col]\n~~~\n"},
		{name: "fence closed three spaces in", before: "```\n[col]\n   ```\n"},
		{name: "fence in a list indented with tabs", before: "- a\n\t- b\n\t\t```\n\t\t[col]\n\t\t```\n"},
		{name: "tilde fence holding backticks", before: "~~~\n```\n~~~\n"},
		{name: "fence holding an opening fence", before: "```\n```markdown\n[col]\n```\n"},
		{name: "html comment", before: "<!--\n[col]\n-->\n"},
		{name: "empty html comment", before: "<!-->\n"},
		{name: "html tag", before: "<div>\n"},
		{name: "less than sign", before: "a < b\n"},
		{name: "strikethrough", before: "~~gone~~\n"},
		{name: "comment opened after a link", before: "See [the docs] <!-- TODO\n\n"},
		{name: "tildes after a link", before: "Press [Enter] ~~~ to continue\n\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := gridParser().Parse([]byte(tt.before + "[col]x[/col]"))
			want := node(
				&MarkdownRootNode{},
				&GlamourNode{Text: tt.before},
				node(&GridColumnNode{}, &GlamourNode{Text: "x"}),
			)

			if Dump(got) != Dump(want) {
				t.Errorf("Parse() got:\n%s\nwant:\n%s", Dump(got), Dump(want))
			}
		})
	}
}

// TestGridParser_BareContainers covers using [row] or [col] on their own, which
// is the shortest way to split a slide.
func TestGridParser_BareContainers(t *testing.T) {
	m := gridParser()

	got := m.Parse([]byte("[row]\n[col]left[/col]\n[col]right[/col]\n[/row]"))
	want := node(
		&MarkdownRootNode{},
		node(
			&GridRowNode{},
			node(&GridColumnNode{}, &GlamourNode{Text: "left"}),
			node(&GridColumnNode{}, &GlamourNode{Text: "right"}),
		),
	)

	if Dump(got) != Dump(want) {
		t.Errorf("Parse() got:\n%s\nwant:\n%s", Dump(got), Dump(want))
	}
}
