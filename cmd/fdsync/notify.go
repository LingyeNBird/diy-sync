package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"fdsync/internal/client"
	"fdsync/internal/protocol"
)

const notifyHelpText = `fdsync notify — send a notification to Windows (and connected host apps).

Usage:
  fdsync notify [--title TITLE] [--level info|success|warn|error] TEXT...
  echo "Build succeeded" | fdsync notify --title "CI" --level success -

Flags:
  --title TITLE   notification title (defaults to this WSL instance / connection name)
  --level LEVEL   info (default), success, warn, or error
`

func notifyCmd(args []string) {
	for _, a := range args {
		if a == "-h" || a == "--help" || a == "help" {
			_, _ = io.WriteString(os.Stdout, notifyHelpText)
			return
		}
	}
	fs := flag.NewFlagSet("notify", flag.ExitOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "state directory")
	credPath := fs.String("credentials", defaultCredentials(), "credentials saved by connect")
	serverURL := fs.String("server", "", "server address when using the shared token")
	token := fs.String("token", os.Getenv("FDSYNC_TOKEN"), "shared token (not needed after connect)")
	pin := fs.String("fingerprint", "", "server certificate fingerprint (with --token and https)")
	title := fs.String("title", "", "notification title")
	level := fs.String("level", "info", "level: info, success, warn, error")
	fs.Usage = func() { _, _ = io.WriteString(os.Stderr, notifyHelpText) }
	pos := parseInterspersed(fs, args)

	body := readText(pos, *title == "")
	if body == "" && *title == "" {
		fatal(errors.New("give a message or --title (see fdsync notify --help)"))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cs, release, err := openClipboardSource(ctx, *dataDir, *credPath, *serverURL, *token, *pin)
	if err != nil {
		fatal(err)
	}
	defer release()
	src, ok := cs.(client.NotifySource)
	if !ok {
		fatal(errors.New("this connection does not support notifications"))
	}
	if err := src.Notify(ctx, protocol.NotifyRequest{
		Title: *title,
		Body:  body,
		Level: *level,
	}); err != nil {
		fatal(err)
	}
	fmt.Println("Notification sent to Windows.")
}
