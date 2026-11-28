package markdown

import (
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/museslabs/kyma/internal/config"
	"github.com/museslabs/kyma/internal/img"
)

// glamourMargin is the horizontal margin glamour reserves around a document,
// on top of the word wrap width it is configured with.
const glamourMargin = 2

type RendererOption func(*Renderer) error

type Renderer struct {
	tr      *glamour.TermRenderer
	wrapped map[int]*glamour.TermRenderer
	parser  *MarkdownParser
	options rendererOptions
}

type rendererOptions struct {
	imgBackend img.ImageBackend
	theme      string
}

func NewRenderer(theme string, options ...RendererOption) (*Renderer, error) {
	tr, err := glamour.NewTermRenderer(glamour.WithStylePath(theme))
	if err != nil {
		return nil, err
	}

	p := NewMarkdownParser()
	p.Register(Prioritized[Parser](NewImageParser(), 1))
	p.Register(Prioritized[Parser](NewCodeBlockParser(), 1))
	p.Register(Prioritized[Parser](NewGridParser(), 1))
	p.Register(Prioritized[Parser](NewGridRowParser(), 2))
	p.Register(Prioritized[Parser](NewGridColumnParser(), 3))

	r := &Renderer{
		tr:      tr,
		wrapped: map[int]*glamour.TermRenderer{},
		parser:  p,
		options: rendererOptions{
			imgBackend: img.Get("chafa"),
			theme:      theme,
		},
	}
	for _, o := range options {
		if err := o(r); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// termRenderer returns a glamour renderer whose output is exactly width cells
// wide. Glamour lays its document out inside a two cell margin that it adds on
// top of the wrap width, so the wrap has to be asked for two cells short.
// Renderers are cached because a slide is re-rendered on every animation frame.
func (r *Renderer) termRenderer(width int) (*glamour.TermRenderer, error) {
	if width <= glamourMargin {
		return r.tr, nil
	}

	if tr, ok := r.wrapped[width]; ok {
		return tr, nil
	}

	tr, err := glamour.NewTermRenderer(
		glamour.WithStylePath(r.options.theme),
		glamour.WithWordWrap(width-glamourMargin),
	)
	if err != nil {
		return nil, err
	}
	r.wrapped[width] = tr

	return tr, nil
}

// glamourMu keeps glamour to one render at a time across slides: its code
// blocks register a chroma style under a lock of their own but read chroma's
// registry outside it, so slides rendered at the same time would race.
var glamourMu sync.Mutex

func (r *Renderer) Render(in string, animating bool, width, height int) (string, error) {
	return r.RenderBytes([]byte(in), animating, width, height)
}

func (r *Renderer) RenderBytes(in []byte, animating bool, width, height int) (string, error) {
	var b strings.Builder

	// Clear kitty images
	if !animating {
		b.WriteString("\x1b_Ga=d\x1b\\")
	}

	if err := r.renderNode(r.parser.Parse(in), animating, width, height, &b); err != nil {
		return "", err
	}

	return b.String(), nil
}

func (r *Renderer) renderNode(n Node, animating bool, width, height int, b *strings.Builder) error {
	if n == nil {
		return nil
	}

	switch n.Kind() {
	case NodeKindMarkdownRoot:
		return r.renderRoot(n.Children(), animating, width, height, b)

	case NodeKindGlamour:
		n := n.(*GlamourNode)

		tr, err := r.termRenderer(width)
		if err != nil {
			return err
		}

		glamourMu.Lock()
		out, err := tr.Render(n.Text)
		glamourMu.Unlock()
		if err != nil {
			return err
		}
		b.WriteString(out)

	case NodeKindError:
		n := n.(*ErrorNode)
		fmt.Fprintf(b, "%s\n", lipgloss.NewStyle().
			Foreground(lipgloss.Color("9")).
			Render("⚠ "+n.Message))

	case NodeKindImage:
		n := n.(*ImageNode)

		// Keep an image from spilling out of the column it was placed in.
		imgWidth, imgHeight := n.Width, n.Height
		if width > 0 && imgWidth > width {
			if imgWidth > 0 {
				imgHeight = imgHeight * width / imgWidth
			}
			imgWidth = width
		}

		limg, err := r.options.imgBackend.Render(n.Path, imgWidth, imgHeight, true)
		if err != nil {
			fmt.Fprintf(b, "[Error rendering image: %s]", n.Label)
			break
		}

		if r.options.imgBackend.SymbolsOnly() {
			b.WriteString(limg)
			break
		}

		himg, err := r.options.imgBackend.Render(n.Path, imgWidth, imgHeight, false)
		if err != nil {
			fmt.Fprintf(b, "[Error rendering image: %s]", n.Label)
			break
		}

		if !animating {
			b.WriteString(ansi.SaveCursor)
			b.WriteString(himg)
			b.WriteString(ansi.RestoreCursor)
			b.WriteString(limg)
		} else {
			b.WriteString(limg)
		}

	case NodeKindCodeBlock:
		n := n.(*CodeBlockNode)

		lines := strings.Split(n.Code, "\n")

		var renderedContent string
		if n.Language != "" {
			lexer := lexers.Get(n.Language)
			if lexer == nil {
				lexer = lexers.Fallback
			}
			lexer = chroma.Coalesce(lexer)
			style := config.GetChromaStyle(r.options.theme)

			renderedContent = r.renderHighlightedCode(n.Code, lines, n, lexer, style)
		} else {
			renderedContent = r.renderPlainCode(lines, n)
		}

		codeWidth := 78
		if width > 0 {
			codeWidth = width
		}
		b.WriteString(lipgloss.NewStyle().Width(codeWidth).Render(renderedContent))
		b.WriteString("\n")

	case NodeKindGrid, NodeKindGridRow, NodeKindGridColumn:
		out, err := r.renderNodeBlock(n, animating, sizing{
			Width:  gridWidth(width),
			Budget: remainingHeight(height, b),
		})
		if err != nil {
			return err
		}
		b.WriteString(out)
		b.WriteString("\n")
		return nil

	default:
		return fmt.Errorf("invalid node kind: %d", n.Kind())
	}

	for _, c := range n.Children() {
		if err := r.renderNode(c, animating, width, height, b); err != nil {
			return err
		}
	}

	return nil
}

// renderRoot lays out the nodes placed directly on a slide. Text and code are
// drawn as one block, as wide as their widest line, so the slide's layout
// aligns them as a whole. Grids and images keep the slide's width.
func (r *Renderer) renderRoot(nodes []Node, animating bool, width, height int, b *strings.Builder) error {
	// A slide that ends on a grid ends on the grid's last row: the blank lines
	// after its tags, or the line break after it, would push a grid that
	// claims the slide's height with span past the slide's bottom.
	end := len(nodes)
	for end > 0 && blankGlamour(nodes[end-1]) {
		end--
	}
	endsOnGrid := end > 0 && isGrid(nodes[end-1])
	if endsOnGrid {
		nodes = nodes[:end]
	}

	// One that starts on a grid starts on the grid's top row, so a grid that
	// claims the height with span fills the slide.
	start := 0
	for start < len(nodes) && blankGlamour(nodes[start]) {
		start++
	}
	if start < len(nodes) && isGrid(nodes[start]) {
		nodes = nodes[start:]
	}

	var out strings.Builder
	var text [][2]int // where the text and code start and end in out
	for _, c := range nodes {
		from := out.Len()
		if err := r.renderNode(c, animating, width, height, &out); err != nil {
			return err
		}
		if k := c.Kind(); k == NodeKindGlamour || k == NodeKindCodeBlock {
			text = append(text, [2]int{from, out.Len()})
		}
	}

	s := out.String()
	if width > 0 {
		s = alignText(s, text, width)
	}
	if endsOnGrid {
		s = strings.TrimSuffix(s, "\n")
	}
	b.WriteString(s)
	return nil
}

// alignText cuts every line of the text and code in s, at the spans given,
// back to the widest of those lines' ink and pads it to that width. Glamour
// and code blocks pad their lines out to the slide's width, which leaves the
// slide's layout nothing to move, and the layout aligns each line on its own.
func alignText(s string, spans [][2]int, width int) string {
	// Tabs are measured as the four spaces the slide draws them as.
	lines := func(sp [2]int) []string {
		return strings.Split(strings.ReplaceAll(s[sp[0]:sp[1]], "\t", "    "), "\n")
	}

	widest := 0
	for _, sp := range spans {
		for _, l := range lines(sp) {
			widest = max(widest, ink(l))
		}
	}
	// Text that fills the slide has nothing to align, and stays as drawn.
	if widest >= width {
		return s
	}

	var b strings.Builder
	last := 0
	for _, sp := range spans {
		b.WriteString(s[last:sp[0]])
		for i, l := range lines(sp) {
			if i > 0 {
				b.WriteByte('\n')
			}
			// An empty piece is where a line break starts the next line.
			if l != "" {
				l = ansi.Truncate(l, widest, "")
				l += strings.Repeat(" ", widest-ansi.StringWidth(l))
			}
			b.WriteString(l)
		}
		last = sp[1]
	}
	b.WriteString(s[last:])
	return b.String()
}

// ink is how many cells of l are drawn: up to its last character other than a
// space, counting a space that shows, such as the background that pads a
// heading or the line through a struck word's last space.
func ink(l string) int {
	drawn, cells, shown := 0, 0, 0
	var state byte
	for len(l) > 0 {
		seq, w, n, next := ansi.DecodeSequence(l, state, nil)
		if w > 0 {
			cells += w
			if seq != " " || shown != 0 {
				drawn = cells
			}
		} else if strings.HasPrefix(seq, "\x1b[") && strings.HasSuffix(seq, "m") {
			shown = shows(strings.Split(seq[2:len(seq)-1], ";"), shown)
		}
		l, state = l[n:], next
	}
	return drawn
}

// The SGR attributes that show on a space.
const (
	attrBackground = 1 << iota
	attrReverse
	attrUnderline
	attrStrike
)

// shows returns which attributes that show on a space text drawn after an SGR
// sequence with params has, given those it had before.
func shows(params []string, attrs int) int {
	for i := 0; i < len(params); i++ {
		sub := strings.Split(params[i], ":")
		p, _ := strconv.Atoi(sub[0])
		switch {
		case p == 0:
			attrs = 0
		case p == 4 && len(sub) > 1 && sub[1] == "0", p == 24:
			attrs &^= attrUnderline
		case p == 4:
			attrs |= attrUnderline
		case p == 7:
			attrs |= attrReverse
		case p == 27:
			attrs &^= attrReverse
		case p == 9:
			attrs |= attrStrike
		case p == 29:
			attrs &^= attrStrike
		case p >= 40 && p <= 47, p >= 100 && p <= 107, p == 48:
			attrs |= attrBackground
		case p == 49:
			attrs &^= attrBackground
		}
		// A colour written with semicolons takes the params after it.
		if (p == 38 || p == 48 || p == 58) && len(sub) == 1 && i+1 < len(params) {
			switch params[i+1] {
			case "5":
				i += 2
			case "2":
				i += 4
			}
		}
	}
	return attrs
}

func isGrid(n Node) bool {
	switch n.Kind() {
	case NodeKindGrid, NodeKindGridRow, NodeKindGridColumn:
		return true
	}
	return false
}

// blankGlamour reports whether n is markdown with nothing but whitespace in
// it, such as the blank lines around a grid's tags.
func blankGlamour(n Node) bool {
	g, ok := n.(*GlamourNode)
	return ok && strings.TrimSpace(g.Text) == ""
}

func WithImageBackend(backend string) RendererOption {
	return func(r *Renderer) error {
		r.options.imgBackend = img.Get(backend)
		return nil
	}
}

func (r *Renderer) formatLineNumber(lineNum, width int) string {
	style := lipgloss.NewStyle().
		Foreground(lipgloss.Color("240")).
		PaddingRight(1)

	lineNumStr := strconv.Itoa(lineNum)
	paddedLineNum := fmt.Sprintf("%*s", width-1, lineNumStr)
	return style.Render(paddedLineNum)
}

func (r *Renderer) getLineNumberWidth(startLine, totalLines int) int {
	if totalLines == 0 {
		return 0
	}
	maxLineNum := startLine + totalLines - 1
	return len(strconv.Itoa(maxLineNum)) + 2
}

func (r *Renderer) renderPlainCode(lines []string, info *CodeBlockNode) string {
	var result strings.Builder
	lineNumberWidth := 0

	if info.ShowLineNumbers {
		lineNumberWidth = r.getLineNumberWidth(info.StartLine, len(lines))
	}

	for i, line := range lines {
		displayLineNum := info.StartLine + i

		if info.ShowLineNumbers {
			result.WriteString(r.formatLineNumber(displayLineNum, lineNumberWidth))
		}

		result.WriteString(line)

		if i < len(lines)-1 {
			result.WriteString("\n")
		}
	}

	return result.String()
}

func (r *Renderer) renderHighlightedCode(
	content string,
	lines []string,
	info *CodeBlockNode,
	lexer chroma.Lexer,
	style *chroma.Style,
) string {
	formatter := formatters.Get("terminal256")
	if formatter == nil {
		return r.renderPlainCode(lines, info)
	}

	iterator, err := lexer.Tokenise(nil, content)
	if err != nil {
		return r.renderPlainCode(lines, info)
	}

	var formattedBuf strings.Builder
	if err := formatter.Format(&formattedBuf, style, iterator); err != nil {
		return r.renderPlainCode(lines, info)
	}

	// Lines left out of the highlighted range are drawn in the theme's comment
	// color, the one it already gives code that steps back.
	dimmed := lipgloss.NewStyle()
	if c := style.Get(chroma.Comment).Colour; c.IsSet() {
		dimmed = dimmed.Foreground(lipgloss.Color(c.String()))
	}

	formattedLines := strings.Split(formattedBuf.String(), "\n")

	// Ensure we have the same number of lines
	for len(formattedLines) < len(lines) {
		formattedLines = append(formattedLines, "")
	}
	if len(formattedLines) > len(lines) {
		formattedLines = formattedLines[:len(lines)]
	}

	var result strings.Builder
	lineNumberWidth := 0

	if info.ShowLineNumbers {
		lineNumberWidth = r.getLineNumberWidth(info.StartLine, len(lines))
	}

	for i, line := range lines {
		displayLineNum := info.StartLine + i
		relativeLineNum := i + 1

		if info.ShowLineNumbers {
			result.WriteString(r.formatLineNumber(displayLineNum, lineNumberWidth))
		}

		if r.shouldHighlightLine(relativeLineNum, info.Ranges) {
			formattedLine := ""
			if i < len(formattedLines) {
				formattedLine = strings.TrimRight(formattedLines[i], " \t\n\r")
			}
			if formattedLine == "" {
				formattedLine = line
			}
			result.WriteString(formattedLine)
		} else {
			result.WriteString(dimmed.Render(line))
		}

		if i < len(lines)-1 {
			result.WriteString("\n")
		}
	}

	return result.String()
}

func (r *Renderer) shouldHighlightLine(lineNum int, ranges []CodeBlockLineRange) bool {
	if len(ranges) == 0 {
		return true // highlight all lines if no ranges specified
	}

	for _, r := range ranges {
		if lineNum >= r.Start && lineNum <= r.End {
			return true
		}
	}
	return false
}
