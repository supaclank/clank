package clankcli

// Drives the first-run connect offer on a real pseudo-terminal, the only
// way to reach the interactive branch: isInteractiveTerminal rejects
// anything that is not a TTY.

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"

	"github.com/supaclank/clank/internal/agent"
)

const (
	keyEsc   = "\x1b"
	keyCtrlC = "\x03"
)

// openConnectTestTTY returns the terminal side to hand the code under
// test and a buffer collecting everything it renders.
func openConnectTestTTY(t *testing.T) (master, tty *os.File, rendered *syncBuffer) {
	t.Helper()
	master, tty, err := pty.Open()
	if err != nil {
		t.Fatalf("open pty: %v", err)
	}
	t.Cleanup(func() {
		_ = tty.Close()
		_ = master.Close()
	})
	if err := pty.Setsize(master, &pty.Winsize{Rows: 40, Cols: 100}); err != nil {
		t.Fatalf("size pty: %v", err)
	}
	rendered = &syncBuffer{}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, readErr := master.Read(buf)
			if n > 0 {
				_, _ = rendered.Write(buf[:n])
			}
			if readErr != nil {
				return
			}
		}
	}()
	return master, tty, rendered
}

// pressWhenVisible sends keys once marker has been rendered.
func pressWhenVisible(ctx context.Context, t *testing.T, master *os.File, rendered *syncBuffer, marker, keys string) {
	t.Helper()
	ticker := time.NewTicker(gatedKeyPollInterval)
	defer ticker.Stop()
	for !strings.Contains(rendered.String(), marker) {
		select {
		case <-ctx.Done():
			t.Errorf("%q never rendered:\n%s", marker, rendered.String())
			return
		case <-ticker.C:
		}
	}
	if _, err := master.WriteString(keys); err != nil {
		t.Errorf("send keys: %v", err)
	}
}

// Dismissing the connect screen means "stop", not "carry on without an
// agent": q, esc and ctrl+c must all cancel the preview before any dev
// server starts.
func TestOfferPreviewAgentConnect_DismissingTheConnectScreenCancelsThePreview(t *testing.T) {
	keys := map[string]string{"q": "q", "esc": keyEsc, "ctrl+c": keyCtrlC}
	for name, key := range keys {
		t.Run(name, func(t *testing.T) {
			for _, env := range credentialEnvNames {
				t.Setenv(env, "")
			}
			client := newConnectTestClient(t)
			master, tty, rendered := openConnectTestTTY(t)

			ctx, cancel := context.WithTimeout(context.Background(), connectProgramTimeout)
			defer cancel()
			go pressWhenVisible(ctx, t, master, rendered, backendLabelFor(agent.BackendCodex), key)

			err := offerPreviewAgentConnect(ctx, client, "", tty, tty)
			if !errors.Is(err, errPreviewConnectAborted) {
				t.Fatalf("err = %v, want errPreviewConnectAborted\nrendered:\n%s", err, rendered.String())
			}
		})
	}
}
