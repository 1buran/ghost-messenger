package htmlpart

import (
	"html"
	"html/template"
	"strings"
)

// TextBody is a rendered plain-text message body.
type TextBody struct {
	// HTML is the escaped body with quotes and code blocks rendered.
	HTML template.HTML
	// Wide reports whether the body contains a code block and needs a wide row.
	Wide bool
}

// codeTags maps the tag line to the canonical language name expected by
// sugar-high. The "code" entry opens a block without syntax highlighting.
var codeTags = map[string]string{
	"go": "go", "golang": "go",
	"php": "php",
	"js":  "javascript", "javascript": "javascript", "jsx": "javascript", "node": "javascript",
	"ts": "typescript", "typescript": "typescript", "tsx": "typescript",
	"py": "python", "python": "python", "python3": "python",
	"c":   "c",
	"cpp": "cpp", "c++": "cpp", "cc": "cpp", "cxx": "cpp",
	"cs": "csharp", "c#": "csharp", "csharp": "csharp", "dotnet": "csharp",
	"java":   "java",
	"kotlin": "kotlin", "kt": "kotlin", "kts": "kotlin",
	"swift": "swift",
	"rs":    "rust", "rust": "rust",
	"rb": "ruby", "ruby": "ruby",
	"html": "html", "htm": "html", "xml": "html",
	"vue": "vue", "svelte": "svelte",
	"css": "css", "scss": "css",
	"json": "json", "jsonc": "json",
	"sql":  "sql",
	"yaml": "yaml", "yml": "yaml",
	"sh": "shell", "bash": "shell", "shell": "shell", "zsh": "shell",
	"md": "markdown", "markdown": "markdown", "mdx": "markdown",
	"toml": "toml",
	"diff": "diff", "patch": "diff",
	"docker": "dockerfile", "dockerfile": "dockerfile",
	"graphql": "graphql", "gql": "graphql",
	"hcl": "hcl", "terraform": "hcl", "tf": "hcl",
	"zig": "zig", "lua": "lua", "elixir": "elixir", "ex": "elixir", "exs": "elixir",
	"powershell": "powershell", "ps1": "powershell", "pwsh": "powershell",
	"glsl": "glsl",
	"code": "code", "plain": "code", "text": "code", "plaintext": "code",
}

// quoteLine reports whether line begins a manual ">" quote and returns its
// content. The marker is ">" with an optional following space.
func quoteLine(line string) (string, bool) {
	if !strings.HasPrefix(line, ">") {
		return "", false
	}
	line = strings.TrimPrefix(line, ">")
	return strings.TrimPrefix(line, " "), true
}

// codeOpen reports whether a line opens a code block. Only a tag at column
// zero is recognized, so ordinary text that contains brackets stays text.
func codeOpen(line string) (tag, lang string, ok bool) {
	if len(line) < 3 || line[0] != '[' || line[len(line)-1] != ']' {
		return "", "", false
	}
	tag = strings.ToLower(line[1 : len(line)-1])
	lang, ok = codeTags[tag]
	return tag, lang, ok
}

// codeBlock renders one fenced code block. The closing marker is consumed by
// the caller; every byte of the code itself is escaped here.
func codeBlock(tag, lang string, code []string) string {
	var b strings.Builder

	b.WriteString(`<div class="msg-code" data-tag="`)
	b.WriteString(html.EscapeString(tag))
	b.WriteByte('"')
	if lang != "code" {
		b.WriteString(` data-lang="`)
		b.WriteString(html.EscapeString(lang))
		b.WriteByte('"')
	}
	b.WriteString(`><pre><code>`)
	b.WriteString(html.EscapeString(strings.Join(code, "\n")))
	b.WriteString(`</code></pre></div>`)

	return b.String()
}

// RenderText escapes a plain-text body, renders its contiguous leading block
// of ">" lines as a quote and its `[lang] ... [/]` blocks as code. Every tag
// is recognized only at column zero; an unclosed block runs to the end.
func RenderText(text string) TextBody {
	var b strings.Builder

	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")

	quoted := 0
	for quoted < len(lines) {
		if _, ok := quoteLine(lines[quoted]); !ok {
			break
		}
		quoted++
	}

	if quoted > 0 {
		b.WriteString(`<blockquote class="msg-quote">`)
		for i, line := range lines[:quoted] {
			if i > 0 {
				b.WriteString("<br>")
			}
			content, _ := quoteLine(line)
			b.WriteString(html.EscapeString(content))
		}
		b.WriteString("</blockquote>")
		// The composer leaves one empty line between the quote and the reply.
		if quoted < len(lines) && lines[quoted] == "" {
			quoted++
		}
	}

	wide := false
	var prose []string
	flushProse := func() {
		if len(prose) == 0 {
			return
		}
		escaped := html.EscapeString(strings.Join(prose, "\n"))
		b.WriteString(strings.ReplaceAll(escaped, "\n", "<br>"))
		prose = prose[:0]
	}

	for i := quoted; i < len(lines); {
		if tag, lang, ok := codeOpen(lines[i]); ok {
			flushProse()
			wide = true
			i++
			start := i
			for i < len(lines) && lines[i] != "[/]" {
				i++
			}
			b.WriteString(codeBlock(tag, lang, lines[start:i]))
			if i < len(lines) {
				i++
			}
			continue
		}
		prose = append(prose, lines[i])
		i++
	}
	flushProse()

	return TextBody{
		HTML: template.HTML(b.String()), //nolint:gosec // every text segment is escaped
		Wide: wide,
	}
}

// TextHTML escapes a plain-text body and renders its contiguous leading block
// of ">" lines as a quote and its code blocks.
func TextHTML(text string) template.HTML {
	return RenderText(text).HTML
}
