package ghost

import (
	"fmt"
	"net/http"
	"time"
)

func handlePing(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintf(w, "<b>Pong!</b> Server time: %s", time.Now().String()) // just a test dynamic updates
}
