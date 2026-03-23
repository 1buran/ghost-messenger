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
		`<div id="peer-%[1]s" class="peer-id-box group %[3]s flex items-center gap-2">`+
			`<div class="h-2 w-2 rounded-full bg-red-900 group-[.online]:bg-green-500 group-[.online]"></div>`+
			`<span class="peer-alias group-[.online]:text-cyan-400 opacity-50 group-[.online]:opacity-100">%[2]s</span></div>`,
		id, alias, status)
}

func MessageTo(id, ts, from, text string) string {
	return fmt.Sprintf(
		`<div id="msg-%s" class="msg-out flex justify-between items-baseline group hover:bg-white/5 px-2">`+
			`<div class="break-words">`+
			`<span class="text-purple-500/50 mr-2">%s</span>`+
			`<span class="text-purple-400 font-bold mr-2">[%s]</span>`+
			`<span class="text-purple-200">%s</span>`+
			`</div>`+
			`<div class="ack-status flex-none ml-2">`+
			`<i data-lucide="check" class="w-3 h-3"></i>`+
			`</div>`+
			`</div>`,
		id, ts, from, text)
}

func MessageFrom(ts, from, text string) string {
	return fmt.Sprintf(
		`<div class="msg-in flex justify-between items-baseline group hover:bg-white/5 px-2">`+
			`<div class="break-words">`+
			`<span class="text-teal-500/50 mr-2">%s</span>`+
			`<span class="text-teal-400 font-bold mr-2">[%s]</span>`+
			`<span class="text-teal-200/90">%s</span>`+
			`</div>`+
			`<div class="ack-status flex-none ml-2">`+
			`<i data-lucide="check" class="w-3 h-3"></i>`+
			`</div>`+
			`</div>`,
		ts, from, text)
}
