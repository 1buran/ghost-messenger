package ghost

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/libp2p/go-libp2p/core/crypto"

	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// localCertStore is the certificate storage needed to bootstrap the local
// device identity.
type localCertStore interface {
	LoadDevice(id types.PeerID) (*protocol.GhostDeviceCert, bool, error)
	SaveDevice(id types.PeerID, cert *protocol.GhostDeviceCert) error
}

// loadLocalCert returns the local device certificate, issuing a self-signed
// master certificate on the first start. A certificate issued by another
// account is loaded as is: that device has no account key and only holds its
// own device key.
func loadLocalCert(
	store localCertStore,
	deviceKey crypto.PrivKey,
	name string,
	now time.Time,
) (*protocol.GhostDeviceCert, identity.Entry, error) {
	if store == nil {
		return nil, identity.Entry{}, errors.New("device cert store is nil")
	}
	if deviceKey == nil {
		return nil, identity.Entry{}, errors.New("device key is nil")
	}

	deviceID, err := identity.DevicePeerID(deviceKey.GetPublic())
	if err != nil {
		return nil, identity.Entry{}, err
	}

	cert, ok, err := store.LoadDevice(deviceID)
	if err != nil {
		return nil, identity.Entry{}, fmt.Errorf("failed to load local device cert: %w", err)
	}
	if !ok {
		cert, err = identity.IssueCert(deviceKey, deviceKey.GetPublic(), name, desktopPlatform(), now)
		if err != nil {
			return nil, identity.Entry{}, fmt.Errorf("failed to issue local device cert: %w", err)
		}
		if err := store.SaveDevice(deviceID, cert); err != nil {
			return nil, identity.Entry{}, fmt.Errorf("failed to save local device cert: %w", err)
		}
	}

	entry, err := identity.VerifyCert(cert)
	if err != nil {
		return nil, identity.Entry{}, fmt.Errorf("failed to verify local device cert: %w", err)
	}
	if entry.DeviceID != deviceID {
		return nil, identity.Entry{}, errors.New("local device cert does not match the device key")
	}
	return cert, entry, nil
}

// desktopPlatform reports whether this process runs on a desktop or web
// platform. Mobile clients leave the certificate platform flag false.
func desktopPlatform() bool {
	switch runtime.GOOS {
	case "android", "ios":
		return false
	default:
		return true
	}
}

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
