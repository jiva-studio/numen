package markdown

import "strings"

// The kinds of HTML block of CommonMark 0.31.2 (section 4.6), numbered as there:
// a block of the first five ends on a line that holds its end marker, and a block
// of the last two ends at a blank line.
const (
	rawHTML = iota + 1
	commentHTML
	instructionHTML
	declarationHTML
	cdataHTML
	blockTagHTML
	tagHTML
)

const maxHTMLHead = 15

func getHTMLBlockType[T string | []byte](text T) int {
	if len(text) < 2 || text[0] != '<' {
		return 0
	}
	head := string(text[1:min(len(text), maxHTMLHead)])
	switch {
	case strings.HasPrefix(head, "!--"):
		return commentHTML
	case head[0] == '?':
		return instructionHTML
	case strings.HasPrefix(head, "![CDATA["):
		return cdataHTML
	case head[0] == '!':
		if len(head) > 1 && isASCIILetter(head[1]) {
			return declarationHTML
		}
		return 0
	}
	if htmlType := getHTMLTagType(strings.ToLower(head)); htmlType != 0 {
		return htmlType
	}
	if isHTMLTagLine(string(text)) {
		return tagHTML
	}
	return 0
}

func getHTMLTagType(head string) int {
	name := strings.TrimPrefix(head, "/")
	end := 0
	for end < len(name) && (isASCIILetter(name[end]) || isDigit(name[end])) {
		end++
	}
	tag, after := name[:end], name[end:]
	isTagEnd := after == "" || strings.ContainsAny(after[:1], " \t\r>")
	if len(name) == len(head) && isRawHTMLTag(tag) && isTagEnd {
		return rawHTML
	}
	if isBlockHTMLTag(tag) && (isTagEnd || strings.HasPrefix(after, "/>")) {
		return blockTagHTML
	}
	return 0
}

func isHTMLBlockEnd[T string | []byte](text T, htmlType int) bool {
	line := string(text)
	switch htmlType {
	case rawHTML:
		line = strings.ToLower(line)
		return strings.Contains(line, "</pre>") || strings.Contains(line, "</script>") ||
			strings.Contains(line, "</style>") || strings.Contains(line, "</textarea>")
	case commentHTML:
		return strings.Contains(line, "-->")
	case instructionHTML:
		return strings.Contains(line, "?>")
	case declarationHTML:
		return strings.Contains(line, ">")
	case cdataHTML:
		return strings.Contains(line, "]]>")
	}
	return false
}

func isHTMLTagLine(text string) bool {
	text = strings.TrimRight(text, " \t\r")
	if len(text) < 3 || text[0] != '<' || text[len(text)-1] != '>' {
		return false
	}
	if text[1] == '/' {
		rest, ok := skipTagName(text[2:])
		return ok && strings.TrimLeft(rest, " \t") == ">"
	}
	rest, ok := skipTagName(text[1:])
	for ok {
		trimmed := strings.TrimLeft(rest, " \t")
		if trimmed == ">" || trimmed == "/>" {
			return true
		}
		if len(trimmed) == len(rest) {
			return false
		}
		rest, ok = skipAttribute(trimmed)
	}
	return false
}

func skipTagName(text string) (string, bool) {
	if !isASCIILetter(text[0]) {
		return text, false
	}
	end := 1
	for end < len(text) && (isASCIILetter(text[end]) || isDigit(text[end]) || text[end] == '-') {
		end++
	}
	return text[end:], true
}

func skipAttribute(text string) (string, bool) {
	if !isASCIILetter(text[0]) && text[0] != '_' && text[0] != ':' {
		return text, false
	}
	end := 1
	for end < len(text) && (isASCIILetter(text[end]) || isDigit(text[end]) || strings.IndexByte("_.:-", text[end]) >= 0) {
		end++
	}
	value := strings.TrimLeft(text[end:], " \t")
	if value == "" || value[0] != '=' {
		return text[end:], true
	}
	return skipAttributeValue(strings.TrimLeft(value[1:], " \t"))
}

func skipAttributeValue(text string) (string, bool) {
	if text == "" {
		return text, false
	}
	if text[0] == '"' || text[0] == '\'' {
		end := strings.IndexByte(text[1:], text[0])
		if end < 0 {
			return text, false
		}
		return text[end+2:], true
	}
	end := 0
	for end < len(text) && strings.IndexByte(" \t\r\"'=<>`", text[end]) < 0 {
		end++
	}
	return text[end:], end > 0
}

func isASCIILetter(b byte) bool { return (b|0x20) >= 'a' && (b|0x20) <= 'z' }

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

func isRawHTMLTag(tag string) bool {
	switch tag {
	case "pre", "script", "style", "textarea":
		return true
	}
	return false
}

func isBlockHTMLTag(tag string) bool {
	switch tag {
	case "address", "article", "aside", "base", "basefont", "blockquote", "body",
		"caption", "center", "col", "colgroup", "dd", "details", "dialog",
		"dir", "div", "dl", "dt", "fieldset", "figcaption", "figure",
		"footer", "form", "frame", "frameset",
		"h1", "h2", "h3", "h4", "h5", "h6", "head", "header", "hr",
		"html", "iframe", "legend", "li", "link", "main", "menu", "menuitem",
		"nav", "noframes", "ol", "optgroup", "option", "p", "param",
		"search", "section", "summary", "table", "tbody", "td",
		"tfoot", "th", "thead", "title", "tr", "track", "ul":
		return true
	}
	return false
}
