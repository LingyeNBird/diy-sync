// fdsync-server is the Windows side: a plain exe (not a service) that serves
// the sync API for the folders in its config.json. On Windows it runs in
// the background with a tray icon (no console window).
//
//	fdsync-server                         run (creates config.json on first start)
//	fdsync-server add-folder ID PATH [RULE...]
//	fdsync-server set-rules ID [RULE...]
//	fdsync-server show-config
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/term"

	"fdsync/internal/logfile"
	"fdsync/internal/notewin"
	"fdsync/internal/server"
	"fdsync/internal/update"
)

const usage = `fdsync-server: the Windows side of fdsync.

Usage:
  fdsync-server [flags]                         run the server
  fdsync-server [flags] add-folder ID PATH [RULE...]
                                                add a sync folder (RULE e.g. "a/" "c/" "!c/**/node_modules/")
  fdsync-server [flags] set-rules ID [RULE...]  replace a folder's scope rules
  fdsync-server [flags] show-config             print the config file location and contents
  fdsync-server [flags] set-password            set the panel password (asks for it)
  fdsync-server version                         print the version

Flags:
`

func main() {
	for _, a := range os.Args[1:] {
		if strings.EqualFold(a, "-toast-activated") || strings.EqualFold(a, "--toast-activated") ||
			strings.EqualFold(a, "-Embedding") || strings.EqualFold(a, "/Embedding") {
			server.HandleToastActivation(context.Background(), nil)
			return
		}
	}
	defaultData := filepath.Join(must(os.UserCacheDir()), "fdsync") // %LOCALAPPDATA%\fdsync on Windows
	dataDir := flag.String("data-dir", defaultData, "data directory (config, indexes)")
	listen := flag.String("listen", "", `override the sync API address from config.json, e.g. "0.0.0.0:7443"`)
	panelListen := flag.String("panel", "", `override the panel address from config.json (default "127.0.0.1:7444")`)
	verbose := flag.Bool("v", false, "debug logging")
	openPanel := flag.Bool("open", false, "open the panel in the browser after starting")
	noTray := flag.Bool("no-tray", false, "no tray icon (Windows): run until stopped with Ctrl+C")
	hostToken := flag.String("host-token", "", "loopback X-Host-Token for trusted local host apps (or $FDSYNC_HOST_TOKEN)")
	exitOnStdinEOF := flag.Bool("exit-on-stdin-eof", false, "shut down gracefully when stdin reaches EOF (for parent process lifecycle); after an upgrade from the panel, exit with code 3 for the parent to start the new version")
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage); flag.PrintDefaults() }
	flag.Parse()
	if a := flag.Args(); len(a) == 1 && a[0] == "version" {
		fmt.Println("fdsync-server", update.Version)
		return
	}

	level := slog.LevelInfo
	if *verbose {
		level = slog.LevelDebug
	}
	if abs, err := filepath.Abs(*dataDir); err == nil {
		*dataDir = abs
	}
	// server.log in the data directory (at most 2 × 5 MB), and the console if any.
	var logOut io.Writer = os.Stderr
	if err := os.MkdirAll(*dataDir, 0o700); err == nil {
		if lf, err := logfile.Open(filepath.Join(*dataDir, "server.log")); err == nil {
			defer lf.Close()
			logOut = io.MultiWriter(lf, ignoreErrors{os.Stderr}) // the file first: a missing console must not stop it
		}
	}
	log := slog.New(slog.NewTextHandler(logOut, &slog.HandlerOptions{Level: level}))
	cfgPath := filepath.Join(*dataDir, "config.json")
	cfg, created, err := server.LoadConfig(cfgPath)
	if err != nil {
		fatal(err)
	}
	if created {
		fmt.Printf("Created %s\nClient token: %s\n\n", cfgPath, cfg.Token)
	}

	switch args := flag.Args(); {
	case len(args) == 0:
	case args[0] == "add-folder" && len(args) >= 3:
		abs, err := filepath.Abs(args[2])
		if err != nil {
			fatal(err)
		}
		for _, f := range cfg.Folders {
			if f.ID == args[1] {
				fatal(fmt.Errorf("folder %q already exists; use set-rules to change its rules", args[1]))
			}
		}
		cfg.Folders = append(cfg.Folders, server.FolderConfig{ID: args[1], Path: abs, Rules: args[3:]})
		if err := server.SaveConfig(cfgPath, cfg); err != nil {
			fatal(err)
		}
		fmt.Printf("Added folder %q → %s with %d rule(s).\n", args[1], abs, len(args[3:]))
		return
	case args[0] == "set-rules" && len(args) >= 2:
		found := false
		for i := range cfg.Folders {
			if cfg.Folders[i].ID == args[1] {
				cfg.Folders[i].Rules = args[2:]
				found = true
			}
		}
		if !found {
			fatal(fmt.Errorf("no folder %q", args[1]))
		}
		if err := server.SaveConfig(cfgPath, cfg); err != nil {
			fatal(err)
		}
		fmt.Printf("Folder %q now has %d rule(s). Restart the server to apply.\n", args[1], len(args[2:]))
		return
	case args[0] == "set-password":
		ownConsole() // a window of its own on Windows: the terminal doesn't wait for this exe
		if runtime.GOOS == "windows" {
			defer time.Sleep(2 * time.Second) // let the result be read before the window closes
		}
		fmt.Print("New panel password: ")
		pw, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Println()
		if err != nil {
			fatal(err)
		}
		fmt.Print("Again: ")
		pw2, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Println()
		if err != nil {
			fatal(err)
		}
		if string(pw) != string(pw2) {
			fatal(fmt.Errorf("the passwords differ"))
		}
		hash, err := server.HashPassword(string(pw))
		if err != nil {
			fatal(err)
		}
		cfg.PasswordHash = hash
		if err := server.SaveConfig(cfgPath, cfg); err != nil {
			fatal(err)
		}
		fmt.Println("Panel password set.")
		return
	case args[0] == "show-config":
		b, _ := os.ReadFile(cfgPath)
		fmt.Printf("%s\n\n%s", cfgPath, b)
		return
	default:
		flag.Usage()
		os.Exit(2)
	}

	if *listen != "" {
		cfg.Listen = *listen
	}
	if *panelListen != "" {
		cfg.PanelListen = *panelListen
	}
	if cfg.PanelListen == "" {
		cfg.PanelListen = "127.0.0.1:7444"
	}
	fmt.Printf("Panel: http://%s/\n", cfg.PanelListen)
	if cfg.PasswordHash == "" {
		fmt.Println("No panel password yet: open the panel on this machine to set one (or run set-password).")
	}
	cfg.DataDir = *dataDir
	tok := strings.TrimSpace(*hostToken)
	if tok == "" {
		tok = strings.TrimSpace(os.Getenv("FDSYNC_HOST_TOKEN"))
	}
	cfg.HostToken = tok
	if len(cfg.Folders) == 0 {
		fmt.Fprintf(os.Stderr, "No sync folders yet. Add one, for example:\n  fdsync-server add-folder projects C:\\Users\\me\\projects \"a/\" \"c/\"\n")
	}
	panelURL := "http://" + cfg.PanelListen + "/"
	// Started again while running (a second double-click): show the panel.
	if alreadyRunning(cfg.PanelListen) {
		if cfg.HostToken != "" {
			fatal(fmt.Errorf("fdsync-server is already running on %s", cfg.PanelListen))
		}
		fmt.Println("fdsync-server is already running; opening the panel.")
		openBrowser(panelURL)
		return
	}
	// The login start runs this exe with the same flags.
	startArgs := []string{"--data-dir", *dataDir}
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "listen" || f.Name == "panel" || f.Name == "v" {
			startArgs = append(startArgs, "--"+f.Name+"="+f.Value.String())
		}
	})
	auto := newRunKey(startArgs)
	if auto != nil {
		cfg.Autostart = auto
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	cfg.Shutdown = stop
	if *exitOnStdinEOF {
		go func() {
			_, _ = io.Copy(io.Discard, os.Stdin)
			log.Info("stdin closed; shutting down")
			stop()
		}()
	}
	// An upgrade from the panel: stop, then start the new exe (same path, same flags).
	var restart atomic.Bool
	cfg.Restart = func() {
		restart.Store(true)
		stop()
	}
	srv, err := server.New(cfg, log)
	if err != nil {
		fatal(err)
	}
	closeSrv := sync.OnceValue(srv.Close)
	defer closeSrv()
	go update.Cleanup() // the previous exe, if this start follows an upgrade

	log.Info("starting", "version", update.Version, "device", srv.Device(), "data", *dataDir)
	if *openPanel || (cfg.PasswordHash == "" && cfg.HostToken == "") { // first start: the panel asks for a password
		go func() {
			time.Sleep(time.Second) // let the listener come up
			openBrowser(panelURL)
		}()
	}
	done := make(chan struct{})
	var runErr error
	go func() {
		runErr = srv.Run(ctx)
		close(done)
	}()
	// Sticky note windows load their page from the panel: start them once it answers.
	stopNotes := make(chan func(), 1)
	go func() {
		for !alreadyRunning(cfg.PanelListen) {
			select {
			case <-done:
				stopNotes <- func() {}
				return
			case <-time.After(300 * time.Millisecond):
			}
		}
		stopNotes <- notewin.Start(srv, *dataDir, log)
	}()
	runUI(ctx, stop, srv, panelURL, auto, done, *noTray)
	<-done
	(<-stopNotes)()
	<-done
	if runErr != nil {
		fatal(runErr)
	}
	if restart.Load() {
		_ = closeSrv() // the new process opens the same indexes
		if *exitOnStdinEOF {
			// A parent process runs this server: it starts the new exe
			// itself (a process started here would have no stdin to wait on
			// and stop at once, and the parent would not know of it).
			log.Info("upgraded; exiting for the parent process to start the new version")
			os.Exit(exitUpgraded)
		}
		if err := relaunch(); err != nil {
			log.Error("restart after upgrade", "err", err)
			showError("fdsync-server", "The upgrade was installed, but starting it failed: "+err.Error()+"\nStart fdsync-server again.")
			return
		}
		log.Info("restarting with the new version")
	}
}

// exitUpgraded is the exit code after an upgrade from the panel when a
// parent process runs the server (--exit-on-stdin-eof): start it again,
// the exe is the new version now.
const exitUpgraded = 3

// relaunch starts this exe (by now the upgraded file) with the same arguments.
func relaunch() error {
	exe, err := update.Executable()
	if err != nil {
		return err
	}
	return exec.Command(exe, os.Args[1:]...).Start()
}

// alreadyRunning reports whether an fdsync panel answers at addr.
func alreadyRunning(addr string) bool {
	c := http.Client{Timeout: time.Second}
	resp, err := c.Get("http://" + addr + "/api/session")
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

type ignoreErrors struct{ w io.Writer }

func (i ignoreErrors) Write(p []byte) (int, error) {
	_, _ = i.w.Write(p)
	return len(p), nil
}

// openBrowser opens url in the default browser.
func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

func must[T any](v T, err error) T {
	if err != nil {
		fatal(err)
	}
	return v
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "fdsync-server:", err)
	showError("fdsync-server", err.Error())
	os.Exit(1)
}
