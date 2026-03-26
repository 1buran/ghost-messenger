package handlers

import (
	"fmt"
	"net/http"
	"time"
)

func Ping(w http.ResponseWriter, r *http.Request) {
	// just a test dynamic updates
	fmt.Fprintf(w, "<b>Pong!</b> Server time: %s", time.Now().String())
}
