package htmlpart

import (
	"fmt"
)

func Contact(id, alias string, online bool) string {
	var status string
	if online {
		status = "online"
	}
	return fmt.Sprintf(
		`<div id="peer-%s" class="peer-id-box %s">`+
			`<div class="status-dot"></div>`+
			`<span class="peer-alias">%s</span>`+
			`</div>`, id, status, alias)
}

func MessageTo(id, ts, from, text string) string {
	return fmt.Sprintf(
		`<div id="msg-%s" class="msg-chat is-out">`+
			`<div>`+
			`<span class="ts">%s</span>`+
			`<span class="name">[%s]</span>`+
			`<span class="txt">%s</span>`+
			`</div>`+
			`<div class="ack-status"><i data-lucide="check"></i></div>`+
			`</div>`, id, ts, from, text)
}

func MessageFrom(ts, from, text string) string {
	return fmt.Sprintf(
		`<div class="msg-chat is-in">`+
			`<div>`+
			`<span class="ts">%s</span>`+
			`<span class="name">[%s]</span>`+
			`<span class="txt">%s</span>`+
			`</div>`+
			`</div>`, ts, from, text)
}

func MessageAlert(ts, text string) string {
	return fmt.Sprintf(
		`<div class="chat-row msg-sys is-alert">`+
			`<span class="ts">%s</span>`+
			`<span class="txt">%s</span>`+
			`</div>`, ts, text)
}

func MessageInfo(ts, text string) string {
	return fmt.Sprintf(
		`<div class="chat-row msg-sys is-info">`+
			`<span class="ts">%s</span>`+
			`<span class="txt">%s</span>`+
			`</div>`, ts, text)
}

func MessageMeet(ts, text string) string {
	return fmt.Sprintf(
		`<div class="msg-chat is-meet">`+
			`<span class="ts">%s</span>`+
			`<span class="txt">%s</span>`+
			`</div>`, ts, text)
}
