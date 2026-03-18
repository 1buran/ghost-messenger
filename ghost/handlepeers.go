package ghost

import (
	"fmt"
	"net/http"
)

func handlePeers(w http.ResponseWriter, r *http.Request) {
	if GlobalHost == nil {
		w.Write([]byte("Offline"))
		return
	}

	peers := GlobalHost.Network().Peers()
	if len(peers) == 0 {
		w.Write([]byte("<div class='text-[0.6rem] opacity-40 italic'>No peers found...</div>"))
		return
	}

	var peersFound []string
	for _, p := range peers {
		protocols, err := GlobalHost.Peerstore().GetProtocols(p)
		if err != nil {
			fmt.Printf("GHOST: GteProtocols error: %s", err.Error())
		}
		for _, proto := range protocols {
			if proto == streamID {
				peersFound = append(peersFound, p.String())
				break
			}
		}
	}
	if len(peersFound) > 0 {
		for _, p := range peersFound {
			fmt.Fprintf(w, `<div class="peer-id-box" onclick="selectPeer('%[1]s'); copyToClipboard('%[1]s')"> %[2]s </div>`, p, GetContactAlias(p))
		}
	} else {
		w.Write([]byte("<div class='text-[0.6rem] opacity-40 italic'>Scanning for peers...</div>"))
	}
}
