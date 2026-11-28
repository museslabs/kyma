package markdown

import (
	"bytes"
	"io"
	"log/slog"
	"slices"
	"strconv"
	"strings"
)

// layoutTags are the container names the layout parsers recognise. Closing tags
// are only honoured for these names, so markdown such as [/etc] stays literal.
// [slot] is not one of them: slots are resolved into the slide before it is
// ever parsed, see [ApplyLayout].
var layoutTags = []string{"grid", "row", "col", "column"}

// Attrs holds the attributes of a layout tag, keyed by their lowercased name.
type Attrs map[string]string

// Get returns the value of key, or def when the attribute is missing or empty.
func (a Attrs) Get(key, def string) string {
	if v, ok := a[key]; ok && v != "" {
		return v
	}
	return def
}

// Int returns the value of key parsed as an integer, or def when the attribute
// is missing or is not a valid number.
func (a Attrs) Int(key string, def int) int {
	v, ok := a[key]
	if !ok || v == "" {
		return def
	}

	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		slog.Warn(
			"invalid layout attribute",
			slog.String("attr", key),
			slog.String("value", v),
		)
		return def
	}

	return n
}

// openTag scans an opening layout tag such as [col span=2] at the reader's
// current position, where the '[' trigger byte has already been consumed. An
// opening tag is only recognised when it opens its line, which is what keeps it
// from colliding with markdown link syntax mid-sentence. The reader is left
// untouched unless the tag matches one of names.
func openTag(r *bytes.Reader, names ...string) (Attrs, bool) {
	start, _ := r.Seek(0, io.SeekCurrent)

	if !atLineStart(r) {
		return nil, false
	}

	name, attrs, ok := scanTag(r)
	if !ok || !slices.Contains(names, name) {
		_, _ = r.Seek(start, io.SeekStart)
		return nil, false
	}

	return attrs, true
}

// closeTag scans a closing layout tag such as [/col] at the reader's current
// position, where the '[' trigger byte has already been consumed, and returns
// the name it closes. Unlike opening tags a closing tag may sit at the end of a
// content line, so that [row]slave[/row] works. The reader is left untouched
// unless a tag matches.
func closeTag(r *bytes.Reader) (string, bool) {
	start, _ := r.Seek(0, io.SeekCurrent)

	rewind := func() (string, bool) {
		_, _ = r.Seek(start, io.SeekStart)
		return "", false
	}

	if b, err := r.ReadByte(); err != nil || b != '/' {
		return rewind()
	}

	var name bytes.Buffer
	for {
		b, err := r.ReadByte()
		if err != nil || b == '\n' {
			return rewind()
		}
		if b == ']' {
			break
		}
		name.WriteByte(b)
	}

	tag := strings.ToLower(strings.TrimSpace(name.String()))
	if !slices.Contains(layoutTags, tag) {
		return rewind()
	}

	// Swallow the line break when the tag ends the line, so the next opening
	// tag still starts one.
	consumeLineEnd(r)

	return tag, true
}

// scanTag reads the body of a tag up to its ']' and splits it into a lowercased
// name and its key=value attributes. When the tag ends its line the line break
// is consumed, so that content does not start with a stray blank line.
func scanTag(r *bytes.Reader) (name string, attrs Attrs, ok bool) {
	var body bytes.Buffer
	for {
		b, err := r.ReadByte()
		if err != nil || b == '\n' {
			return "", nil, false
		}
		if b == ']' {
			break
		}
		body.WriteByte(b)
	}

	consumeLineEnd(r)

	fields := splitFields(body.String())
	if len(fields) == 0 {
		return "", nil, false
	}

	name = strings.ToLower(fields[0])
	attrs = Attrs{}

	for _, f := range fields[1:] {
		k, v, isPair := strings.Cut(f, "=")
		if !isPair {
			slog.Warn(
				"ignoring layout attribute with no value",
				slog.String("tag", name),
				slog.String("attr", f),
			)
			continue
		}
		attrs[strings.ToLower(strings.TrimSpace(k))] = unquote(v)
	}

	return name, attrs, true
}

// splitFields splits a tag body on whitespace, keeping quoted values such as
// pad="1 2" in a single field.
func splitFields(s string) []string {
	var (
		fields []string
		field  strings.Builder
		quote  byte
	)

	flush := func() {
		if field.Len() > 0 {
			fields = append(fields, field.String())
			field.Reset()
		}
	}

	for i := range len(s) {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
			field.WriteByte(c)
		case c == '"' || c == '\'':
			quote = c
			field.WriteByte(c)
		case c == ' ' || c == '\t':
			flush()
		default:
			field.WriteByte(c)
		}
	}
	flush()

	return fields
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}

// atLineStart reports whether the byte just consumed opens its line, meaning it
// is preceded only by whitespace or by another tag that just closed. The reader
// position is preserved.
func atLineStart(r *bytes.Reader) bool {
	pos, _ := r.Seek(0, io.SeekCurrent)
	defer func() { _, _ = r.Seek(pos, io.SeekStart) }()

	// pos-1 holds the byte that was just consumed, so scan back from pos-2.
	for i := pos - 2; i >= 0; i-- {
		if _, err := r.Seek(i, io.SeekStart); err != nil {
			return false
		}

		b, err := r.ReadByte()
		if err != nil {
			return false
		}
		// A ']' here ended the previous tag, so [grid][col] reads as two tags
		// while a link in the middle of a sentence still does not.
		if b == '\n' || b == ']' {
			return true
		}
		if b != ' ' && b != '\t' {
			return false
		}
	}

	return true
}

// scanFence copies a fenced code block verbatim, so that layout tags written
// inside one are documented rather than laid out. The fence's first character
// c has already been consumed, and the reader is left untouched when what
// follows is not a fence. The block closes on a line holding nothing but at
// least as many of c as opened it, indented no more than three columns past
// the opening fence, so a fence nested in a list item closes where markdown
// closes it.
func scanFence(r *bytes.Reader, c byte) (string, bool) {
	start, _ := r.Seek(0, io.SeekCurrent)
	indent, _ := indentBefore(r, start-1)
	// A fence opened at most three columns in may be at the top level, where
	// its closing line is indented three columns at most.
	if indent <= 3 {
		indent = 0
	}

	open := 1
	for {
		b, err := r.ReadByte()
		if err != nil || b != c {
			if err == nil {
				_ = r.UnreadByte()
			}
			break
		}
		open++
	}
	if open < 3 {
		_, _ = r.Seek(start, io.SeekStart)
		return "", false
	}

	info, ok := readLine(r)
	out := bytes.NewBufferString(strings.Repeat(string(c), open-1) + info)

	// An unterminated fence takes the rest of the input, which is what a
	// markdown renderer does with one too.
	for ok {
		var line string
		line, ok = readLine(r)
		out.WriteString(line)
		if isClosingFence(line, c, open, indent) {
			break
		}
	}

	return out.String(), true
}

// isClosingFence reports whether line closes a fence of n characters c whose
// opening line was indented by indent columns.
func isClosingFence(line string, c byte, n, indent int) bool {
	t := strings.TrimRight(line, " \t\r\n")
	fence := strings.TrimLeft(t, " \t")
	return len(fence) >= n &&
		strings.Trim(fence, string(c)) == "" &&
		columns(t[:len(t)-len(fence)]) <= indent+3
}

// indentBefore measures, in columns, the spaces and tabs in front of position
// pos, and reports whether they open the line.
func indentBefore(r *bytes.Reader, pos int64) (int, bool) {
	start := pos
	b := []byte{0}
	for ; start > 0; start-- {
		if _, err := r.ReadAt(b, start-1); err != nil || (b[0] != ' ' && b[0] != '\t') {
			break
		}
	}
	ws := make([]byte, pos-start)
	_, _ = r.ReadAt(ws, start)
	return columns(string(ws)), start == 0 || b[0] == '\n'
}

// columns is how wide the spaces and tabs in s are, with tab stops every four
// columns as markdown has them.
func columns(s string) int {
	n := 0
	for _, c := range s {
		if c == '\t' {
			n += 4 - n%4
		} else {
			n++
		}
	}
	return n
}

// scanComment copies an HTML comment verbatim, so that what an author hid in
// one stays hidden. It stops at the "-->" that closes the comment, which a
// closing tag may follow on the same line. The opening '<' has already been
// consumed, and the reader is left untouched when what follows is not a
// comment.
func scanComment(r *bytes.Reader) (string, bool) {
	start, _ := r.Seek(0, io.SeekCurrent)

	open := make([]byte, 3)
	if n, _ := r.Read(open); n < 3 || string(open) != "!--" {
		_, _ = r.Seek(start, io.SeekStart)
		return "", false
	}

	// The dashes that open the comment can close it too, as in <!-->.
	out := bytes.NewBufferString("<!--")
	for !bytes.HasSuffix(out.Bytes()[len("<!"):], []byte("-->")) {
		// An unterminated comment takes the rest of the input, as it does in
		// markdown.
		b, err := r.ReadByte()
		if err != nil {
			return out.String(), true
		}
		out.WriteByte(b)
	}

	return out.String(), true
}

// readLine reads the rest of the current line, line break included, reporting
// false when the input ended first.
func readLine(r *bytes.Reader) (string, bool) {
	var out bytes.Buffer
	for {
		b, err := r.ReadByte()
		if err != nil {
			return out.String(), false
		}
		out.WriteByte(b)
		if b == '\n' {
			return out.String(), true
		}
	}
}

// consumeLineEnd consumes the rest of the current line together with its line
// break, reporting whether that remainder was blank. The reader is left where
// it started when it was not.
func consumeLineEnd(r *bytes.Reader) bool {
	start, _ := r.Seek(0, io.SeekCurrent)

	for {
		b, err := r.ReadByte()
		if err != nil {
			return true
		}
		if b == '\n' {
			return true
		}
		if b != ' ' && b != '\t' && b != '\r' {
			_, _ = r.Seek(start, io.SeekStart)
			return false
		}
	}
}
