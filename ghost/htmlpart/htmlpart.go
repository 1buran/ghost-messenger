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
		`<div id="peer-%[1]s" data-id="%[1]s" class="peer-id-box group %[3]s flex items-center gap-2">`+
			`<div class="h-2 w-2 rounded-full bg-red-900 group-[.online]:bg-green-500 group-[.online]"></div>`+
			`<span class="peer-alias group-[.online]:text-cyan-400 opacity-50 group-[.online]:opacity-100">%[2]s</span></div>`,
		id, alias, status)
}
