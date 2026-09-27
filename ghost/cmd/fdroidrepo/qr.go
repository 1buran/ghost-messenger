package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/1buran/ghost-messenger/ghost/logging"
)

const (
	// qrSchemeSecure and qrSchemePlain are the client's own schemes: it parses
	// the first as https and the second as http, which is what keeps a private
	// repository with credentials inside a single scanned code.
	qrSchemeSecure = "fdroidrepos"
	qrSchemePlain  = "fdroidrepo"
	// qrLevel, qrModuleSize and qrMargin shape a code that is scanned off a
	// screen: medium error correction, twelve pixels per module and the four
	// module quiet zone the standard asks for.
	qrLevel      = "M"
	qrModuleSize = "12"
	qrMargin     = "4"
	// qrDirName is the directory under the repository cache the codes land in.
	qrDirName = "qr"
)

// keystoreFingerprintRE reads the SHA-256 line of keytool -list -v.
var keystoreFingerprintRE = regexp.MustCompile(`SHA256: ([0-9A-Fa-f:]+)`)

// qrCodes are the two URIs the F-Droid client accepts.
type qrCodes struct {
	// credentials carries the reader name, the password and the fingerprint, so
	// one scan sets the repository up without typing anything.
	credentials string
	// address carries neither: it is the code for a phone that asks for the
	// password by hand, and it is safe to keep around.
	address string
}

// buildQRCodes assembles the URIs. The client moves the userinfo of such a URI
// into its username and password fields, and compares the fingerprint with the
// certificate that signed the index; with it in place the client asks for no
// confirmation.
func buildQRCodes(cfg *publishConfig, fingerprint string) (qrCodes, error) {
	address, err := url.Parse(cfg.repoURL)
	if err != nil {
		return qrCodes{}, fmt.Errorf("failed to parse the repository address %q: %w", cfg.repoURL, err)
	}
	if address.Host == "" {
		return qrCodes{}, fmt.Errorf("the repository address %q has no host", cfg.repoURL)
	}

	withCredentials := *address
	switch address.Scheme {
	case "https":
		withCredentials.Scheme = qrSchemeSecure
	case "http":
		withCredentials.Scheme = qrSchemePlain
	default:
		return qrCodes{}, fmt.Errorf("the repository address %q is neither http nor https", cfg.repoURL)
	}
	// url.UserPassword escapes what the userinfo cannot carry, so a password
	// with a colon, an at sign or a slash still scans.
	withCredentials.User = url.UserPassword(cfg.basicUser, cfg.basicPass)
	withCredentials.RawQuery = url.Values{"fingerprint": {fingerprint}}.Encode()

	return qrCodes{credentials: withCredentials.String(), address: address.String()}, nil
}

// indexFingerprint returns the SHA-256 of the certificate that signs the index,
// which is the fingerprint a client shows and verifies.
func indexFingerprint(ctx context.Context, keystore *keystoreConfig) (string, error) {
	out, err := runCommand(ctx, "keytool", "-list", "-v",
		"-keystore", keystore.storeFile,
		"-storepass", keystore.storePass,
		"-alias", keystore.indexAlias,
	)
	if err != nil {
		return "", err
	}
	match := keystoreFingerprintRE.FindStringSubmatch(out)
	if match == nil {
		return "", fmt.Errorf("failed to read the certificate of the %s alias out of the keystore", keystore.indexAlias)
	}
	// keytool prints the digest with colons; the client expects plain hex.
	return strings.ToUpper(strings.ReplaceAll(match[1], ":", "")), nil
}

// writeQRCodesFor builds and writes the codes of one repository. They land in
// the cache directory: a code with the credentials is a password kept in an
// image, so it does not belong in the project or in the home directory.
func writeQRCodesFor(ctx context.Context, cfg *publishConfig, keystore *keystoreConfig, log *logging.Logger) error {
	if err := cfg.validate(); err != nil {
		return err
	}
	fingerprint, err := indexFingerprint(ctx, keystore)
	if err != nil {
		return err
	}
	codes, err := buildQRCodes(cfg, fingerprint)
	if err != nil {
		return err
	}

	dir := filepath.Join(cacheDir(), "ghost-messenger-fdroid", qrDirName)
	if err := writeQRCodes(ctx, codes, dir, log); err != nil {
		return err
	}
	log.Success("scan a code from the phone and compare the fingerprint", "address", codes.address, "fingerprint", fingerprint)
	return nil
}

// writeQRCodes encodes both URIs into PNGs and reports where they landed. The
// one with the credentials is written readable by its owner only, because the
// password is inside it.
func writeQRCodes(ctx context.Context, codes qrCodes, dir string, log *logging.Logger) error {
	if _, err := exec.LookPath("qrencode"); err != nil {
		return errors.New("failed to find qrencode, which encodes the codes: install it, for example with pacman -S qrencode")
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("failed to create %s: %w", dir, err)
	}

	wanted := []struct {
		name    string
		payload string
		secret  bool
	}{
		{name: "fdroid-repo-with-credentials.png", payload: codes.credentials, secret: true},
		{name: "fdroid-repo.png", payload: codes.address},
	}
	for _, code := range wanted {
		path := filepath.Join(dir, code.name)
		if _, err := runCommand(ctx, "qrencode", "-l", qrLevel, "-s", qrModuleSize, "-m", qrMargin, "-o", path, code.payload); err != nil {
			return err
		}
		mode := os.FileMode(0o644)
		if code.secret {
			mode = 0o600
		}
		if err := os.Chmod(path, mode); err != nil {
			return fmt.Errorf("failed to set the mode of %s: %w", path, err)
		}
		log.Success("wrote a QR code", "file", path, "credentials", code.secret)
		if code.secret {
			log.Warn("the code with the credentials carries the reader password: delete it once the phone has the repository", "file", path)
		}
	}
	return nil
}
