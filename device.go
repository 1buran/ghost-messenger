package ghost

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/types"
)

// deviceName returns the human-readable name written to this device's
// certificate. Android exposes its model through getprop; the web and desktop
// builds use the machine hostname. The fallback appends a short device suffix
// so two devices of the same platform remain distinguishable.
func deviceName(id types.PeerID) string {
	if runtime.GOOS == "android" {
		if model := androidModel(); model != "" {
			return truncateDeviceName(model)
		}
	}
	if host, err := os.Hostname(); err == nil {
		if name := truncateDeviceName(host); name != "" && !strings.EqualFold(name, "localhost") {
			return name
		}
	}
	return fallbackDeviceName(id)
}

func androidModel() string {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, "/system/bin/getprop", "ro.product.model").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func fallbackDeviceName(id types.PeerID) string {
	platform := "Ghost"
	switch runtime.GOOS {
	case "android":
		platform = "Android"
	case "darwin":
		platform = "macOS"
	case "windows":
		platform = "Windows"
	case "linux":
		platform = "Linux"
	}

	suffix := string(types.ShortID(id))
	if len(suffix) > 6 {
		suffix = suffix[:6]
	}
	return platform + " " + suffix
}

func truncateDeviceName(name string) string {
	name = strings.TrimSpace(name)
	if len(name) <= identity.MaxDeviceName {
		return name
	}
	return strings.ToValidUTF8(name[:identity.MaxDeviceName], "")
}
