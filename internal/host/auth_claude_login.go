package host

// `claude auth login` relay for hosts that run on the user's own
// machine. The CLI opens the browser, completes through its localhost
// callback (or a pasted code), and stores the login itself; clank only
// surfaces the URL and observes the outcome.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
)

// ErrClaudeLoginIncomplete is returned when `claude auth login` exits
// cleanly but the machine still has no stored claude login.
var ErrClaudeLoginIncomplete = errors.New("claude auth login finished without signing in")

// EnvHome points the spawned claude at the home whose login the host
// reports on.
const EnvHome = "HOME"

// claudeLoginSession is one in-flight `claude auth login` run.
type claudeLoginSession struct {
	cmd      *exec.Cmd
	stdin    io.WriteCloser
	cancelFn context.CancelFunc
	urlCh    chan string   // receives the authorize URL once
	doneCh   chan struct{} // closed once output is drained and the process reaped

	mu       sync.Mutex
	lastLine string
	waitErr  error
}

// startClaudeLogin spawns the CLI on plain pipes; it needs no terminal.
// configDir is the CLAUDE_CONFIG_DIR override, empty for the default.
func startClaudeLogin(homeDir, configDir string) (*claudeLoginSession, error) {
	// Session lifetime is gated by close(), not by a request context.
	runCtx, cancel := context.WithCancel(context.Background())

	cmd := exec.CommandContext(runCtx, claudeBinary, "auth", "login")
	// Env-borne auth would outrank the stored login this flow creates.
	env := scrubEnv(os.Environ(), EnvClaudeCodeOAuthToken, EnvAnthropicAPIKey, EnvAnthropicAuthToken, EnvHome, EnvClaudeConfigDir)
	env = append(env, EnvHome+"="+homeDir)
	if configDir != "" {
		env = append(env, EnvClaudeConfigDir+"="+configDir)
	}
	cmd.Env = env

	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("stdin pipe: %w", err)
	}
	pr, pw, err := os.Pipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("output pipe: %w", err)
	}
	cmd.Stdout = pw
	cmd.Stderr = pw
	if err := cmd.Start(); err != nil {
		cancel()
		_ = pr.Close()
		_ = pw.Close()
		if errors.Is(err, exec.ErrNotFound) {
			return nil, ErrClaudeCLIUnavailable
		}
		return nil, err
	}
	_ = pw.Close()

	s := &claudeLoginSession{
		cmd:      cmd,
		stdin:    stdin,
		cancelFn: cancel,
		urlCh:    make(chan string, 1),
		doneCh:   make(chan struct{}),
	}
	go s.readLoop(pr)
	return s, nil
}

func (s *claudeLoginSession) readLoop(out *os.File) {
	defer close(s.doneCh)
	defer out.Close()

	urlSent := false
	scanner := bufio.NewScanner(out)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		s.mu.Lock()
		s.lastLine = line
		s.mu.Unlock()
		if urlSent {
			continue
		}
		if u := claudeAuthorizeURLPattern.FindString(line); u != "" {
			s.urlCh <- u
			urlSent = true
		}
	}
	err := s.cmd.Wait()
	s.mu.Lock()
	s.waitErr = err
	s.mu.Unlock()
}

// awaitURL blocks until the CLI prints its authorize URL, ctx expires,
// or the subprocess exits without one.
func (s *claudeLoginSession) awaitURL(ctx context.Context) (string, error) {
	select {
	case u := <-s.urlCh:
		return u, nil
	case <-ctx.Done():
		return "", fmt.Errorf("timed out waiting for authorize URL: %w", ctx.Err())
	case <-s.doneCh:
		select {
		case u := <-s.urlCh:
			return u, nil
		default:
			return "", fmt.Errorf("claude auth login exited before authorize URL appeared%s", s.lastLineSuffix())
		}
	}
}

// awaitExit blocks until the CLI exits and reports a non-zero exit with
// the CLI's last output line as the reason.
func (s *claudeLoginSession) awaitExit(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return fmt.Errorf("timed out waiting for claude auth login: %w", ctx.Err())
	case <-s.doneCh:
	}
	s.mu.Lock()
	err := s.waitErr
	s.mu.Unlock()
	if err != nil {
		return fmt.Errorf("claude auth login: %w%s", err, s.lastLineSuffix())
	}
	return nil
}

func (s *claudeLoginSession) lastLineSuffix() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lastLine == "" {
		return ""
	}
	return ": " + s.lastLine
}

func (s *claudeLoginSession) submitCode(code string) error {
	_, err := io.WriteString(s.stdin, code+"\n")
	return err
}

// close kills the subprocess and waits for it to be reaped. Idempotent.
func (s *claudeLoginSession) close() {
	s.cancelFn()
	_ = s.stdin.Close()
	<-s.doneCh
}
