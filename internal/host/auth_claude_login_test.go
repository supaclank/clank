package host

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/supaclank/clank/internal/agent"
)

// Claude Code moved its authorize URL from claude.com/cai/oauth to
// claude.ai/oauth; a host-pinned pattern made Connect Provider fail with
// "setup-token exited before authorize URL appeared".
func TestClaudeAuthorizeURLPattern(t *testing.T) {
	t.Parallel()
	urls := []string{
		"https://claude.com/cai/oauth/authorize?code=true&client_id=cid&state=s",
		"https://claude.ai/oauth/authorize?IXeR3m9xGVWVxQwRVb_Y7FLOiyCGuPo9Y65nAsMntCB0",
	}
	for _, u := range urls {
		if got := claudeAuthorizeURLPattern.FindString("  visit: " + u + "  "); got != u {
			t.Errorf("FindString(%q) = %q", u, got)
		}
	}
	if got := claudeAuthorizeURLPattern.FindString("see https://docs.claude.com/en/docs/claude-code"); got != "" {
		t.Errorf("matched a non-authorize URL: %q", got)
	}
}

func newLocalLoginAuthManager(t *testing.T) (*AuthManager, string) {
	t.Helper()
	a, dir := newTestAuthManager(t)
	a.EnableClaudeCLIFallback()
	return a, dir
}

// withoutKeychain keeps a developer's real macOS claude login from
// satisfying the presence check.
func withoutKeychain(t *testing.T) {
	t.Helper()
	orig := lookPath
	lookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	t.Cleanup(func() { lookPath = orig })
}

// On a local host the claude CLI finishes sign-in through its own
// localhost callback: no code is pasted and clank stores no token.
func TestAuthManager_LocalClaudeLogin_SelfCompletes(t *testing.T) {
	t.Setenv("FAKE_MODE", "self-complete")
	a, dir := newLocalLoginAuthManager(t)

	start, err := a.StartOAuthCodeFlow(context.Background(), ProviderAnthropicClaudeCode)
	if err != nil {
		t.Fatalf("StartOAuthCodeFlow: %v", err)
	}
	if !strings.HasPrefix(start.VerificationURL, "https://claude.ai/oauth/authorize?") {
		t.Errorf("verification URL: %q", start.VerificationURL)
	}
	if !waitForFlowState(t, a, start.FlowID, agent.DeviceFlowSuccess, 5*time.Second) {
		st, _ := a.GetFlowStatus(context.Background(), start.FlowID)
		t.Fatalf("flow never reached success; last state=%v err=%q", st.State, st.Error)
	}
	if tok := a.AnthropicOAuthToken(); tok != "" {
		t.Errorf("local login must not store a clank token, got %q", tok)
	}
	if !claudeCredentialsFileExists(filepath.Join(dir, ".claude")) {
		t.Error("claude login was not stored under the host's home")
	}
	infos, err := a.ListProviders(context.Background(), "")
	if err != nil {
		t.Fatalf("ListProviders: %v", err)
	}
	found := false
	for _, info := range infos {
		if info.ProviderID != ProviderAnthropicClaudeCode {
			continue
		}
		found = true
		if !info.Connected {
			t.Error("provider not reported connected after local login")
		}
	}
	if !found {
		t.Error("Claude subscription provider missing from ListProviders")
	}
}

func TestStartClaudeLogin_MissingCLI(t *testing.T) {
	prev := claudeBinary
	claudeBinary = "clank-test-no-such-claude-binary"
	t.Cleanup(func() { claudeBinary = prev })

	if _, err := startClaudeLogin(t.TempDir(), ""); !errors.Is(err, ErrClaudeCLIUnavailable) {
		t.Fatalf("startClaudeLogin error = %v, want ErrClaudeCLIUnavailable", err)
	}
}

// The CLI stores its login under CLAUDE_CONFIG_DIR when set; looking
// only in ~/.claude reported a completed sign-in as incomplete.
func TestAuthManager_LocalClaudeLogin_CustomConfigDir(t *testing.T) {
	t.Setenv("FAKE_MODE", "self-complete")
	withoutKeychain(t)
	a, home := newLocalLoginAuthManager(t)
	configDir := filepath.Join(t.TempDir(), "claude-config")
	a.lookupEnv = mapEnv(map[string]string{EnvClaudeConfigDir: configDir})

	start, err := a.StartOAuthCodeFlow(context.Background(), ProviderAnthropicClaudeCode)
	if err != nil {
		t.Fatalf("StartOAuthCodeFlow: %v", err)
	}
	if !waitForFlowState(t, a, start.FlowID, agent.DeviceFlowSuccess, 5*time.Second) {
		st, _ := a.GetFlowStatus(context.Background(), start.FlowID)
		t.Fatalf("flow never reached success; last state=%v err=%q", st.State, st.Error)
	}
	if !claudeCredentialsFileExists(configDir) {
		t.Error("login not stored in the custom config dir")
	}
	if claudeCredentialsFileExists(filepath.Join(home, ".claude")) {
		t.Error("login leaked into the default config dir")
	}
}

// A clank-stored credential is injected ahead of the CLI's own login,
// so a stale one would make the fresh sign-in a no-op.
func TestAuthManager_LocalClaudeLogin_ClearsStoredCredential(t *testing.T) {
	t.Setenv("FAKE_MODE", "self-complete")
	a, _ := newLocalLoginAuthManager(t)
	if err := a.writeAnthropicCredential(ProviderAnthropicClaudeCode, "sk-ant-oat01-stale"); err != nil {
		t.Fatalf("seed stored credential: %v", err)
	}

	start, err := a.StartOAuthCodeFlow(context.Background(), ProviderAnthropicClaudeCode)
	if err != nil {
		t.Fatalf("StartOAuthCodeFlow: %v", err)
	}
	if !waitForFlowState(t, a, start.FlowID, agent.DeviceFlowSuccess, 5*time.Second) {
		st, _ := a.GetFlowStatus(context.Background(), start.FlowID)
		t.Fatalf("flow never reached success; last state=%v err=%q", st.State, st.Error)
	}
	if env := a.AnthropicEnv(); env != nil {
		t.Errorf("stored credential still injected after local login: %v", env)
	}
}

func TestAuthManager_LocalClaudeLogin_PastedCode(t *testing.T) {
	t.Parallel()
	a, _ := newLocalLoginAuthManager(t)

	start, err := a.StartOAuthCodeFlow(context.Background(), ProviderAnthropicClaudeCode)
	if err != nil {
		t.Fatalf("StartOAuthCodeFlow: %v", err)
	}
	if err := a.SubmitAuthCode(context.Background(), ProviderAnthropicClaudeCode, start.FlowID, "VALIDCODE"); err != nil {
		t.Fatalf("SubmitAuthCode: %v", err)
	}
	st, err := a.GetFlowStatus(context.Background(), start.FlowID)
	if err != nil {
		t.Fatalf("GetFlowStatus: %v", err)
	}
	if st.State != agent.DeviceFlowSuccess {
		t.Fatalf("flow state=%v err=%q, want success", st.State, st.Error)
	}
}

func TestAuthManager_LocalClaudeLogin_BadCode(t *testing.T) {
	withoutKeychain(t)
	a, _ := newLocalLoginAuthManager(t)

	start, err := a.StartOAuthCodeFlow(context.Background(), ProviderAnthropicClaudeCode)
	if err != nil {
		t.Fatalf("StartOAuthCodeFlow: %v", err)
	}
	err = a.SubmitAuthCode(context.Background(), ProviderAnthropicClaudeCode, start.FlowID, "BADCODE")
	if err == nil {
		t.Fatal("SubmitAuthCode: want error for a rejected code")
	}
	if !strings.Contains(err.Error(), "invalid_grant") {
		t.Errorf("error should carry the CLI's reason, got %q", err)
	}
}

// `claude auth login` exits 0 when its stdin closes without a sign-in,
// so a clean exit alone must not count as success.
func TestAuthManager_LocalClaudeLogin_ExitWithoutLoginIsError(t *testing.T) {
	t.Setenv("FAKE_MODE", "login-exits-signed-out")
	withoutKeychain(t)
	a, _ := newLocalLoginAuthManager(t)

	start, err := a.StartOAuthCodeFlow(context.Background(), ProviderAnthropicClaudeCode)
	if err != nil {
		t.Fatalf("StartOAuthCodeFlow: %v", err)
	}
	if !waitForFlowState(t, a, start.FlowID, agent.DeviceFlowError, 5*time.Second) {
		st, _ := a.GetFlowStatus(context.Background(), start.FlowID)
		t.Fatalf("flow state=%v, want error", st.State)
	}
	st, _ := a.GetFlowStatus(context.Background(), start.FlowID)
	if !strings.Contains(st.Error, ErrClaudeLoginIncomplete.Error()) {
		t.Errorf("flow error = %q, want %q", st.Error, ErrClaudeLoginIncomplete)
	}
}

func TestAuthManager_LocalClaudeLogin_NoURL(t *testing.T) {
	t.Setenv("FAKE_MODE", "no-url-no-token")
	a, _ := newLocalLoginAuthManager(t)

	if _, err := a.StartOAuthCodeFlow(context.Background(), ProviderAnthropicClaudeCode); err == nil {
		t.Fatal("StartOAuthCodeFlow: want error when the CLI prints no URL")
	}
}

func TestAuthManager_LocalClaudeLogin_Cancel(t *testing.T) {
	t.Parallel()
	a, _ := newLocalLoginAuthManager(t)

	start, err := a.StartOAuthCodeFlow(context.Background(), ProviderAnthropicClaudeCode)
	if err != nil {
		t.Fatalf("StartOAuthCodeFlow: %v", err)
	}
	a.flowMu.Lock()
	done := a.flows[start.FlowID].done
	a.flowMu.Unlock()

	if err := a.CancelFlow(context.Background(), start.FlowID); err != nil {
		t.Fatalf("CancelFlow: %v", err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("login subprocess not torn down after cancel")
	}
	st, err := a.GetFlowStatus(context.Background(), start.FlowID)
	if err != nil {
		t.Fatalf("GetFlowStatus: %v", err)
	}
	if st.State != agent.DeviceFlowCanceled {
		t.Errorf("flow state=%v, want canceled", st.State)
	}
}
