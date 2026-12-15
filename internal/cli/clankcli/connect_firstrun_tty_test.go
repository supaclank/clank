//go:build !race

package clankcli

// Drives the first-run connect offer on a real pseudo-terminal, the only
// way to reach the interactive branch: isInteractiveTerminal rejects
// anything that is not a TTY.
//
// Excluded under -race: on a real terminal bubbletea's shutdown closes
// the input file while its reader goroutine (muesli/cancelreader) still
// reads the descriptor, which the detector reports inside those libraries.

import (
	"context"
	"errors"
	"fmt"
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

// pressWhenVisible sends keys once marker has been rendered. The
// returned channel yields the outcome; callers must receive from it
// before the test ends.
func pressWhenVisible(ctx context.Context, master *os.File, rendered *syncBuffer, marker, keys string) <-chan error {
	pressed := make(chan error, 1)
	go func() {
		ticker := time.NewTicker(gatedKeyPollInterval)
		defer ticker.Stop()
		for !strings.Contains(rendered.String(), marker) {
			select {
			case <-ctx.Done():
				pressed <- fmt.Errorf("%q never rendered", marker)
				return
			case <-ticker.C:
			}
		}
		_, err := master.WriteString(keys)
		pressed <- err
	}()
	return pressed
}

// dismissKeys are the keys that leave the connect screen.
var dismissKeys = map[string]string{"q": "q", "esc": keyEsc, "ctrl+c": keyCtrlC}

// Dismissing the connect screen means "stop", not "carry on without an
// agent": q, esc and ctrl+c must all abort the offer.
func TestOfferPreviewAgentConnect_DismissingTheConnectScreenAborts(t *testing.T) {
	for name, key := range dismissKeys {
		t.Run(name, func(t *testing.T) {
			for _, env := range credentialEnvNames {
				t.Setenv(env, "")
			}
			client := newConnectTestClient(t)
			master, tty, rendered := openConnectTestTTY(t)

			ctx, cancel := context.WithTimeout(context.Background(), connectProgramTimeout)
			defer cancel()
			pressed := pressWhenVisible(ctx, master, rendered, backendLabelFor(agent.BackendCodex), key)

			err := offerPreviewAgentConnect(ctx, client, "", tty, tty)
			cancel()
			if pressErr := <-pressed; pressErr != nil {
				t.Errorf("drive connect screen: %v", pressErr)
			}
			if !errors.Is(err, errPreviewConnectAborted) {
				t.Fatalf("err = %v, want errPreviewConnectAborted\nrendered:\n%s", err, rendered.String())
			}
		})
	}
}

// A preview entry point must treat the aborted offer as a clean exit:
// say so and return before asking the host to start anything. Starting
// would fail here — the worktree does not exist — so a nil error also
// shows no start was attempted.
func TestRunHostedGitHubPullRequestPreview_DismissingTheConnectScreenCancels(t *testing.T) {
	for _, env := range credentialEnvNames {
		t.Setenv(env, "")
	}
	client := newConnectTestClient(t)
	master, tty, rendered := openConnectTestTTY(t)

	ctx, cancel := context.WithTimeout(context.Background(), connectProgramTimeout)
	defer cancel()
	pressed := pressWhenVisible(ctx, master, rendered, backendLabelFor(agent.BackendCodex), "q")

	err := runHostedGitHubPullRequestPreview(ctx, client, "no-such-worktree", "", "", tty, tty)
	cancel()
	if pressErr := <-pressed; pressErr != nil {
		t.Errorf("drive connect screen: %v", pressErr)
	}
	if err != nil {
		t.Fatalf("a dismissed connect screen must exit cleanly, got: %v\nrendered:\n%s", err, rendered.String())
	}
	waitForRendered(t, rendered, previewCanceledNotice)
}

// waitForRendered fails unless text reaches the terminal; output is
// read off the pty asynchronously, so it can trail the call that wrote it.
func waitForRendered(t *testing.T, rendered *syncBuffer, text string) {
	t.Helper()
	deadline := time.Now().Add(connectProgramTimeout)
	for !strings.Contains(rendered.String(), text) {
		if time.Now().After(deadline) {
			t.Fatalf("%q never rendered:\n%s", text, rendered.String())
		}
		time.Sleep(gatedKeyPollInterval)
	}
}
