package clankcli

// First-run connect: an entry point that is about to need an agent asks
// once, up front, when this machine has no agent signed in at all. The
// preview overlay's whole point is summoning an agent, so discovering
// there is none only when you press the hotkey is the wrong order.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/supaclank/clank/internal/agent"
	"github.com/supaclank/clank/internal/config"
	daemonclient "github.com/supaclank/clank/internal/daemonclient"
	"github.com/supaclank/clank/internal/host"
	"github.com/supaclank/clank/internal/tui"
)

// connectProviderListTimeout caps the catalog read that decides whether
// to ask. The local host answers in milliseconds; a slow read must not
// stall an entry point that would otherwise work fine.
const connectProviderListTimeout = 10 * time.Second

// agentConnectState is what an entry point knows about this machine's
// agents after the first-run check. Distinguishing "we asked and there
// is none" from "we couldn't ask" keeps callers from warning about a
// state they never actually observed.
type agentConnectState int

const (
	// agentConnectUnknown means the provider catalog couldn't be read.
	agentConnectUnknown agentConnectState = iota
	agentConnected
	agentNotConnected
	// agentConnectDeclined means the user backed out of the interactive
	// connect UI instead of continuing with a connected agent.
	agentConnectDeclined
)

// errPreviewConnectAborted ends the run when the user dismisses the
// first-run connect UI. Not a failure — callers exit quietly on it.
var errPreviewConnectAborted = errors.New("preview canceled from the connect screen")

const previewCanceledNotice = "Preview canceled."

// ensureAgentConnected offers the connect flow when no backend on this
// machine has a connected provider, and reports the state it leaves
// behind plus the backend the user connected or continued with in the
// UI (empty when the UI never ran or ended without one).
//
// backendFlag, when set, scopes the offer to that backend — the caller
// already said which agent they want, so asking again is noise.
//
// A non-interactive terminal and a catalog that can't be read return
// without asking; a dismissed prompt reports agentConnectDeclined.
func ensureAgentConnected(ctx context.Context, client *daemonclient.Client, backendFlag agent.BackendType, in io.Reader, out io.Writer) (agentConnectState, agent.BackendType) {
	state := readAgentConnectState(ctx, client, backendFlag)
	if state != agentNotConnected {
		return state, ""
	}

	fmt.Fprintln(out, "No allowed coding-agent harness has working authentication yet.")
	if !isInteractiveTerminal(in, out) {
		fmt.Fprintf(out, "To use one, %s.\n", connectHint)
		return agentNotConnected, ""
	}

	result, err := showConnectUI(ctx, client, backendFlag, in, out)
	switch classifyConnectUIResult(result, err) {
	case connectUIDeclined:
		return agentConnectDeclined, ""
	case connectUIFailed:
		fmt.Fprintf(out, "Could not connect an agent: %v\n", err)
		// The error is the last harness reviewed; another one may have
		// been connected earlier in the same run.
		return readAgentConnectState(ctx, client, backendFlag), ""
	}
	if err != nil {
		// Connected, but the default could not be saved: still use it.
		fmt.Fprintf(out, "warning: %v\n", err)
	}
	fmt.Fprintf(out, "Allowed %s.\n", result.Backend)
	return agentConnected, result.Backend
}

// connectUIOutcome is how a finished connect UI run ended.
type connectUIOutcome int

const (
	connectUIDeclined connectUIOutcome = iota
	connectUIFailed
	connectUIConnected
)

// classifyConnectUIResult reads showConnectUI's return. A cancel wins
// over any error, and a connected run whose only error is a failed
// default save still counts as connected.
func classifyConnectUIResult(result tui.ConnectResult, err error) connectUIOutcome {
	switch {
	case result.IsCanceled:
		return connectUIDeclined
	case err != nil && (result.ErrorMessage != "" || !result.IsConnected):
		return connectUIFailed
	case !result.IsConnected:
		return connectUIDeclined
	}
	return connectUIConnected
}

// readAgentConnectState reports whether any allowed backend (only
// backendFlag, when set) has a connected provider.
func readAgentConnectState(ctx context.Context, client *daemonclient.Client, backendFlag agent.BackendType) agentConnectState {
	listCtx, cancel := context.WithTimeout(ctx, connectProviderListTimeout)
	defer cancel()
	prefs, err := config.LoadPreferences()
	if err != nil {
		return agentConnectUnknown
	}
	backends := agent.AllBackends
	if backendFlag != "" {
		backends = []agent.BackendType{backendFlag}
	}
	for _, bt := range backends {
		if !prefs.IsHarnessAllowed(string(bt)) {
			continue
		}
		providers, listErr := client.Host(host.HostLocal).ListAuthProviders(listCtx, bt)
		if listErr != nil {
			// Say nothing: whatever broke the host will surface through the
			// caller's own work with a far better error than a guess here.
			return agentConnectUnknown
		}
		if agent.IsBackendConnected(providers, bt) {
			return agentConnected
		}
	}
	return agentNotConnected
}

// offerPreviewAgentConnect is `clank preview`'s first-run hook. It maps
// the --backend flag onto the connect offer and returns the backend
// flag value the preview should resolve: the harness chosen in the
// connect UI when there was one, otherwise backendFlag unchanged. A
// terminal that can't be asked still gets its app served, with a
// warning; backing out of the UI returns errPreviewConnectAborted.
func offerPreviewAgentConnect(ctx context.Context, client *daemonclient.Client, backendFlag string, in io.Reader, out io.Writer) (string, error) {
	var backend agent.BackendType
	if backendFlag != "" {
		parsed, err := agent.ParseBackend(backendFlag)
		if err != nil {
			return "", err
		}
		backend = parsed
	}
	state, chosen := ensureAgentConnected(ctx, client, backend, in, out)
	switch state {
	case agentNotConnected:
		fmt.Fprintln(out, "The preview still serves your app; its agent hotkey won't work until then.")
	case agentConnectDeclined:
		return "", errPreviewConnectAborted
	}
	if chosen != "" {
		return string(chosen), nil
	}
	return backendFlag, nil
}
