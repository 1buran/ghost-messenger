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
		w.Write([]byte("No peers found..."))
		return
	}

	w.Write([]byte("<ul>"))
	for _, p := range peers {
		fmt.Fprintf(w, "<li>Nearby: %s</li>", p.String())
	}
	w.Write([]byte("</ul>"))
}
