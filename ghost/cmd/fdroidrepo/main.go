package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/1buran/ghost-messenger/ghost/logging"
)

const (
	// logComponent is the name the command prints in the console log column.
	logComponent = "fdroidrepo"
	// defaultIndexAlias signs the repository index. The app key and the index
	// key share one keystore, because that is what the android build reads.
	defaultIndexAlias = "fdroid"
	// defaultAPKName is the name the APK carries inside the repository. It is
	// stable, so every release replaces the previous file instead of piling up.
	defaultAPKName = "app-release.apk"
)

func main() {
	os.Exit(run())
}

// run parses the flags, builds the repository and publishes it. It returns the
// process exit code.
func run() int {
	log := logging.New(logComponent)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	flags := flag.NewFlagSet(logComponent, flag.ContinueOnError)
	apkPath := flags.String("apk", "", "signed release APK (default: android/app/build/outputs/apk/release/app-release.apk)")
	noBuild := flags.Bool("no-build", false, "do not run ./gradlew assembleRelease")
	noPublish := flags.Bool("no-publish", false, "build the repository locally and stop before the upload")
	outDir := flags.String("out", "", "repository output directory (default: ~/.cache/ghost-messenger-fdroid/repo)")
	envPath := flags.String("env", "", "publish environment file (default: ~/.config/ghost-messenger/publish.env)")
	serveAddr := flags.String("serve", "", "after building, serve the repository on this address, for example :8080")
	check := flags.Bool("check", false, "check the published repository through the Worker and exit")
	qr := flags.Bool("qr", false, "write the QR codes that add the repository to a phone and exit")
	if err := flags.Parse(os.Args[1:]); err != nil {
		return 2
	}

	root, err := projectRoot()
	if err != nil {
		log.Fail("failed to publish", "error", err)
		return 1
	}
	repo, err := readRepoConfig(root)
	if err != nil {
		log.Fail("failed to publish", "error", err)
		return 1
	}

	// The repository address lives in the publish file, because the index
	// carries it; the credentials inside it are only needed to upload, to
	// check and to serve the repository locally.
	publish, err := readPublish(envOrDefault(*envPath, ".config", "ghost-messenger", "publish.env"))
	if err != nil {
		log.Fail("failed to publish", "error", err)
		return 1
	}
	if *check {
		if err := publish.validate(); err != nil {
			log.Fail("failed to check", "error", err)
			return 1
		}
		if err := newChecker(publish, log).run(ctx); err != nil {
			log.Fail("failed to check", "error", err)
			return 1
		}
		log.Success("the repository is installable", "url", publish.repoURL)
		return 0
	}

	keystore, err := readKeystore(root)
	if err != nil {
		log.Fail("failed to publish", "error", err)
		return 1
	}
	if *qr {
		if err := writeQRCodesFor(ctx, publish, keystore, log); err != nil {
			log.Fail("failed to build the QR codes", "error", err)
			return 1
		}
		return 0
	}
	if !*noPublish || *serveAddr != "" {
		if err := publish.validate(); err != nil {
			log.Fail("failed to publish", "error", err)
			return 1
		}
	}

	if *apkPath == "" {
		*apkPath = filepath.Join(root, "android", "app", "build", "outputs", "apk", "release", defaultAPKName)
	}
	if !*noBuild {
		if err := buildRelease(ctx, root, *apkPath, log); err != nil {
			log.Fail("failed to publish", "error", err)
			return 1
		}
	}

	task := &task{
		root:     root,
		outDir:   envOrDefault(*outDir, cacheDir(), "ghost-messenger-fdroid", "repo"),
		apkPath:  *apkPath,
		apkName:  defaultAPKName,
		address:  publish.repoURL,
		repo:     repo,
		keystore: keystore,
	}
	files, err := task.build(ctx)
	if err != nil {
		log.Fail("failed to publish", "error", err)
		return 1
	}
	log.Success("built the repository", "dir", task.outDir, "files", len(files))

	if !*noPublish {
		pub := newPublisher(publish, log)
		for _, file := range files {
			if err := pub.put(ctx, file, task.outDir); err != nil {
				log.Fail("failed to publish", "error", err)
				return 1
			}
		}
		for _, file := range files {
			if err := pub.verify(ctx, file); err != nil {
				log.Fail("failed to publish", "error", err)
				return 1
			}
		}
		log.Success("published the repository", "url", publish.repoURL, "files", len(files))
	}

	if *serveAddr != "" {
		if err := serveRepository(ctx, *serveAddr, task.outDir, publish, log); err != nil {
			log.Fail("failed to publish", "error", err)
			return 1
		}
	}
	return 0
}

// buildRelease runs the Gradle release build, which signs the APK with the key
// keystore.properties points at.
func buildRelease(ctx context.Context, root, apkPath string, log *logging.Logger) error {
	gradlew := filepath.Join(root, "android", "gradlew")
	if _, err := os.Stat(gradlew); err != nil {
		return fmt.Errorf("failed to build the release APK: %s is missing, run the xc build task first", gradlew)
	}
	if _, err := os.Stat(filepath.Join(root, "android", "app", "libs", "ghost.aar")); err != nil {
		return errors.New("failed to build the release APK: android/app/libs/ghost.aar is missing, run the xc build task first")
	}
	if _, err := runCommandIn(ctx, filepath.Join(root, "android"), gradlew, "--quiet", "assembleRelease"); err != nil {
		return err
	}
	if _, err := os.Stat(apkPath); err != nil {
		return fmt.Errorf("failed to build the release APK: %s is missing afterwards", apkPath)
	}
	log.Success("built the release APK", "apk", apkPath)
	return nil
}

// envOrDefault returns the flag value when it is set and a path below the home
// directory otherwise. An absolute first part is joined as it is, so a cache
// directory stays where the platform put it instead of moving under the home
// directory.
func envOrDefault(value string, parts ...string) string {
	if value != "" {
		return value
	}
	if len(parts) > 0 && filepath.IsAbs(parts[0]) {
		return filepath.Join(parts...)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(parts...)
	}
	return filepath.Join(append([]string{home}, parts...)...)
}

// cacheDir returns the user cache directory, or the temporary directory when
// the platform has none.
func cacheDir() string {
	if dir, err := os.UserCacheDir(); err == nil {
		return dir
	}
	return os.TempDir()
}
