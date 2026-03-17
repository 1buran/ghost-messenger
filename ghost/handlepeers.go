package ghost

import (
	"fmt"
	"net/http"
)

func handlePeers(w http.ResponseWriter, r *http.Request) {
	if GlobalHost == nil {
		w.Write([]byte("Node is not started..."))
		return
	}

	peers := GlobalHost.Network().Peers()
	if len(peers) == 0 {
		w.Write([]byte("<div class='text-[0.6rem] opacity-40 italic'>No peers found...</div>"))
		return
	}

	for _, p := range peers {
		fmt.Fprintf(w, `<div class="peer-id-box" onclick="document.getElementById('targetID').value='%[1]s'; copyToClipboard('%[1]s')">
                %[1]s </div>`, p.String())
	}
}
