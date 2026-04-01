package htmlpart

import (
	"fmt"
)

func Contact(id, alias string, online, bot bool) string {
	var status, class string
	if online {
		status = "online"
	}

	icon := "ghost"
	if bot {
		icon = "bot"
		class = "is-bot"
	}
	return fmt.Sprintf(
		`<div id="peer-%[1]s" class="peer-id-box %[2]s %[5]s">`+
			`<i data-lucide="%[4]s" stroke-width="1.5" class="status-icon w-3.5 h-3.5 flex-none opacity-80"></i>`+
			`<span class="peer-alias">%[3]s</span>`+
			`</div>`, id, status, alias, icon, class)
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

func MessageSubscribe(ts, text string) string {
	return fmt.Sprintf(
		`<div class="msg-chat is-subscribe">`+
			`<span class="ts">%s</span>`+
			`<span class="txt">%s</span>`+
			`</div>`, ts, text)
}

func MessageUnsubscribe(ts, text string) string {
	return fmt.Sprintf(
		`<div class="msg-chat is-unsubscribe">`+
			`<span class="ts">%s</span>`+
			`<span class="txt">%s</span>`+
			`</div>`, ts, text)
}

func MessageImageFrom(ts, from, bs64, title string) string {
	var caption string
	if title != "" {
		caption = fmt.Sprintf(`<p class="p-2 text-[0.65rem] opacity-70 border-t border-white/5">%s</p>`, title)
	}
	return fmt.Sprintf(
		`<div class="msg-chat is-in">`+
			`<span class="ts">%s</span>`+
			`<span class="name">%s:</span>`+
			`<div class="txt">`+
			`<div class="mt-2 rounded-lg border border-white/5 overflow-hidden bg-black/20 max-w-[280px]">`+
			`<img src="data:image/jpeg;base64,%s" class="w-full h-auto block" />%s</div>`+
			`</div></div>`, ts, from, bs64, caption)

}

func MessageImageTo(id, ts, from, bs64, title string) string {
	return fmt.Sprintf(
		`<div id="msg-%s" class="msg-chat is-out">`+
			`<span class="ts">%s</span>`+
			`<span class="name">[%s]</span>`+
			`<div class="txt">`+
			`<div class="mt-2 rounded-lg border border-white/5 overflow-hidden bg-black/20 max-w-[280px]">`+
			`<img src="data:image/jpeg;base64,%s" class="w-full h-auto block" />%s</div>`+

			`<div class="ack-status"><i data-lucide="check"></i></div>`+
			`</div>`, id, ts, from, bs64, title)
}
