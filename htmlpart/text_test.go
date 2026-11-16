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
