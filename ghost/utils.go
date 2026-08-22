package ghost

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

// note: https://github.com/golang/go/issues/20455
func fixTimezone() {
	// todo: this execs an Android-only binary from init() on every platform;
	// on desktop/web it always fails (harmless but noisy/racy). Move it to an
	// Android-specific build tag or check the OS first.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/system/bin/getprop", "persist.sys.timezone").Output()
	if err != nil {
		return
	}
	z, err := time.LoadLocation(strings.TrimSpace(string(out)))
	if err != nil {
		return
	}
	time.Local = z
}
