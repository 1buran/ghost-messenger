package htmlpart

import "testing"

func TestTextHTML(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: ""},
		{name: "plain", in: "hello", want: "hello"},
		{name: "lines", in: "hello\nworld", want: "hello<br>world"},
		{
			name: "quote and answer",
			in:   "> one\n> two\n\nanswer",
			want: `<blockquote class="msg-quote">one<br>two</blockquote>answer`,
		},
		{
			name: "quote without spaces and an empty quoted line",
			in:   ">one\n>\n> two\nanswer",
			want: `<blockquote class="msg-quote">one<br><br>two</blockquote>answer`,
		},
		{
			name: "quote only",
			in:   "> one\n",
			want: `<blockquote class="msg-quote">one</blockquote>`,
		},
		{
			name: "escape",
			in:   "> <b>\n\nx & y",
			want: `<blockquote class="msg-quote">&lt;b&gt;</blockquote>x &amp; y`,
		},
		{
			name: "quote after body stays text",
			in:   "answer\n> later",
			want: "answer<br>&gt; later",
		},
		{
			name: "crlf",
			in:   "> one\r\n> two\r\n\r\nanswer",
			want: `<blockquote class="msg-quote">one<br>two</blockquote>answer`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := string(TextHTML(tt.in)); got != tt.want {
				t.Fatalf("❌ TextHTML(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestRenderTextCodeBlocks(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want string
		wide bool
	}{
		{
			name: "go block",
			in:   "[go]\nif x {\n}\n[/]",
			want: `<div class="msg-code" data-tag="go" data-lang="go"><pre><code>if x {
}</code></pre></div>`,
			wide: true,
		},
		{
			name: "unclosed block runs to end",
			in:   "before\n[php]\necho 1;",
			want: `before<div class="msg-code" data-tag="php" data-lang="php"><pre><code>echo 1;</code></pre></div>`,
			wide: true,
		},
		{
			name: "plain code",
			in:   "[code]\nif x then y\n[/]",
			want: `<div class="msg-code" data-tag="code"><pre><code>if x then y</code></pre></div>`,
			wide: true,
		},
		{
			name: "alias and escape",
			in:   "[js]\nif (a < b) {}\n[/]",
			want: `<div class="msg-code" data-tag="js" data-lang="javascript"><pre><code>if (a &lt; b) {}</code></pre></div>`,
			wide: true,
		},
		{
			name: "tags inside code stay literal",
			in:   "[go]\n[php]\n[/go]\n[/]",
			want: `<div class="msg-code" data-tag="go" data-lang="go"><pre><code>[php]
[/go]</code></pre></div>`,
			wide: true,
		},
		{
			name: "text before and after block",
			in:   "a\n[code]\nx\n[/]\nb",
			want: `a<div class="msg-code" data-tag="code"><pre><code>x</code></pre></div>b`,
			wide: true,
		},
		{
			name: "blank line before block",
			in:   "a\n\n[code]\nx\n[/]",
			want: `a<br><div class="msg-code" data-tag="code"><pre><code>x</code></pre></div>`,
			wide: true,
		},
		{
			name: "two blocks",
			in:   "[go]\nx\n[/]\n[php]\ny\n[/]",
			want: `<div class="msg-code" data-tag="go" data-lang="go"><pre><code>x</code></pre></div><div class="msg-code" data-tag="php" data-lang="php"><pre><code>y</code></pre></div>`,
			wide: true,
		},
		{
			name: "quote and code",
			in:   "> q\n\n[go]\nx\n[/]",
			want: `<blockquote class="msg-quote">q</blockquote><div class="msg-code" data-tag="go" data-lang="go"><pre><code>x</code></pre></div>`,
			wide: true,
		},
		{
			name: "unknown tag stays text",
			in:   "[foo]\nbar",
			want: "[foo]<br>bar",
		},
		{
			name: "indented tag stays text",
			in:   "  [go]\nbar",
			want: "  [go]<br>bar",
		},
		{
			name: "closing marker outside block stays text",
			in:   "[/]\nbar",
			want: "[/]<br>bar",
		},
		{
			name: "crlf",
			in:   "[go]\r\nx\r\n[/]",
			want: `<div class="msg-code" data-tag="go" data-lang="go"><pre><code>x</code></pre></div>`,
			wide: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := RenderText(tt.in)
			if string(got.HTML) != tt.want || got.Wide != tt.wide {
				t.Fatalf("❌ RenderText(%q) = (%q, %t), want (%q, %t)", tt.in, got.HTML, got.Wide, tt.want, tt.wide)
			}
		})
	}
}

func TestQuoteLine(t *testing.T) {
	t.Parallel()

	tests := []struct {
		line    string
		content string
		ok      bool
	}{
		{line: "> text", content: "text", ok: true},
		{line: ">text", content: "text", ok: true},
		{line: ">", content: "", ok: true},
		{line: "> text ", content: "text ", ok: true},
		{line: "text", content: "", ok: false},
		{line: "", content: "", ok: false},
	}

	for _, tt := range tests {
		content, ok := quoteLine(tt.line)
		if content != tt.content || ok != tt.ok {
			t.Fatalf("❌ quoteLine(%q) = (%q, %t), want (%q, %t)", tt.line, content, ok, tt.content, tt.ok)
		}
	}
}
