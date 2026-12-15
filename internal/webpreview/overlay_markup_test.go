package webpreview

import (
	"strings"
	"testing"
)

func TestOverlayLauncherRemainsDiscoverableWhenPromptIsHidden(t *testing.T) {
	t.Parallel()
	js := string(overlayJS)
	for _, want := range []string{
		`<button class="launcher"`,
		`<div class="coachmark"`,
		"ui.launcher.classList.toggle('visible', store.box === 'hidden')",
		"acknowledgeLauncher",
		"launcherActivity(store.agent, store.aborting)",
		"animateLauncherIntoBox",
		"ui.box.animate(",
		".box.morphing",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("overlay.js launcher wiring missing %q", want)
		}
	}
	if strings.Contains(js, ".box.hidden") {
		t.Error("the prompt box should minimize into the launcher through state, not a second hidden box mode")
	}
}

func TestOverlayWorkingStateHasIndependentProgressIndicator(t *testing.T) {
	t.Parallel()
	js := string(overlayJS)
	for _, want := range []string{
		`<span class="activity-spinner"`,
		`<div class="agent-progress"`,
		"ui.progress.classList.toggle('visible', busy)",
		"ui.send.innerHTML = busy ? ICONS.stop : ICONS.send",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("overlay.js explicit progress wiring missing %q", want)
		}
	}
}

func TestOverlayChatExpansionIsDiscoverableAndKeyboardAccessible(t *testing.T) {
	t.Parallel()
	js := string(overlayJS)
	for _, want := range []string{
		`<button class="chat-toggle"`,
		`aria-label="Show conversation"`,
		`Cmd+Shift+E`,
		`e.code === 'KeyE' && (e.metaKey || e.ctrlKey) && e.shiftKey`,
		`e.target.closest('.beta, .scchip, .chat-toggle')`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("overlay.js chat expansion affordance missing %q", want)
		}
	}
}

func TestOverlayCompletedLauncherHasGreenBorder(t *testing.T) {
	t.Parallel()
	js := string(overlayJS)
	if !strings.Contains(js, `.launcher[data-state="done"] { border-color:#22c55e;`) {
		t.Error("overlay.js completed launcher must carry an explicit green border")
	}
}

func TestOverlayStructuredTranscriptWiring(t *testing.T) {
	t.Parallel()
	js, tx := string(overlayJS), string(transcriptJS)
	for _, want := range []string{"upsertTranscriptPart", "createTranscriptRenderer"} {
		if !strings.Contains(js, want) {
			t.Errorf("overlay.js structured transcript wiring missing %q", want)
		}
	}
	for _, want := range []string{"renderMarkdown", "renderToolCall", "renderThinking"} {
		if !strings.Contains(tx, want) {
			t.Errorf("transcript.js missing %q", want)
		}
	}
	if strings.Contains(js, "streamText") {
		t.Error("overlay.js must project live parts by id instead of maintaining a separate text-only stream")
	}
}

func TestOverlayLauncherUsesCurrentClankMark(t *testing.T) {
	t.Parallel()
	js := string(overlayJS)
	if got := strings.Count(js, `class="launcher-mark-corner"`); got != 4 {
		t.Errorf("launcher corner blocks = %d, want 4", got)
	}
	if got := strings.Count(js, `class="launcher-mark-dash"`); got != 8 {
		t.Errorf("launcher edge dashes = %d, want 8 (two per edge)", got)
	}
	if !strings.Contains(js, `class="launcher-mark-field"`) {
		t.Error("overlay.js current Clank mark missing its translucent field")
	}
	for _, want := range []string{
		`<svg width="27" height="27" viewBox="2.5 2.5 19 19"`,
		`class="launcher-mark-corner" x="2.5" y="2.5" width="4.5" height="4.5"`,
		`class="launcher-mark-dash" x="8" y="4.25" width="3.5" height="1"`,
		`class="launcher-mark-dash" x="4.25" y="8" width="1" height="3.5"`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("overlay.js current Clank proportions missing %q", want)
		}
	}
	if strings.Contains(js, `stroke-dasharray=`) {
		t.Error("continuous SVG dash phase misaligns the launcher's visible edge segments")
	}
}

// TestOverlayBusyDerivesFromActivityNotRawAgent guards against a regression
// where busy was computed from store.agent alone: the Stop control and
// progress row would then flip back to idle mid-abort, before abort()'s
// request resolves, because launcherActivity's 'stopping' state (aborting
// === true, agent already 'done') was never consulted.
func TestOverlayBusyDerivesFromActivityNotRawAgent(t *testing.T) {
	t.Parallel()
	js := string(overlayJS)
	if !strings.Contains(js, "const busy = activity.isBusy;") {
		t.Error("overlay.js render() must derive busy from activity.isBusy, not store.agent alone")
	}
	if strings.Contains(js, "const busy = store.agent === 'thinking' || store.agent === 'working';") {
		t.Error("overlay.js must not reintroduce the raw store.agent busy check that drops aborting")
	}
}

// TestOverlayLauncherMorphDoesNotReplayEntryAnimation guards the morph→box
// transition: removing .morphing without a follow-up suppressor lets
// .box.visible's boxIn animation restart from opacity:0, so the box
// flashes invisible right after the 420ms morph settles.
func TestOverlayLauncherMorphDoesNotReplayEntryAnimation(t *testing.T) {
	t.Parallel()
	js := string(overlayJS)
	for _, want := range []string{
		".box.morphing, .box.morphed",
		"classList.replace('morphing', 'morphed')",
		"classList.remove('morphed')",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("overlay.js morph-settle wiring missing %q", want)
		}
	}
}

// TestOverlayLauncherRegainsFocusOnHide guards keyboard access: once the
// persistent launcher shipped, hiding the box (Escape, ⌘E) left focus on a
// now-invisible element instead of the launcher that replaces it.
func TestOverlayLauncherRegainsFocusOnHide(t *testing.T) {
	t.Parallel()
	js := string(overlayJS)
	if !strings.Contains(js, "setTimeout(() => ui.launcher.focus({ preventScroll: true }), 0);") {
		t.Error("overlay.js setBox('hidden') must restore focus to ui.launcher")
	}
}

// TestOverlayLauncherAcknowledgementRetriesOnFailure guards the client-side
// mirror of the server-side persist-then-flip fix: clearing
// store.launcherCoachmark before the POST resolves would drop the retry on
// a failed save just like the Go handler did.
func TestOverlayLauncherAcknowledgementRetriesOnFailure(t *testing.T) {
	t.Parallel()
	js := string(overlayJS)
	if !strings.Contains(js, "store.launcherCoachmark = false; // only clear once persisted") {
		t.Error("overlay.js acknowledgeLauncher must clear launcherCoachmark only after the POST succeeds")
	}
}

// TestOverlayComposerSelectorIsClassScoped guards the composer wiring:
// ui.input was once selected with a bare $('textarea'), and adding the
// plan-notes textarea earlier in the markup silently captured it —
// Enter-to-send and the send button both read the wrong (hidden, empty)
// element. The composer must carry its own class and be selected by it.
func TestOverlayComposerSelectorIsClassScoped(t *testing.T) {
	t.Parallel()
	js := string(overlayJS)
	if strings.Contains(js, "$('textarea')") {
		t.Error("overlay.js selects a bare $('textarea'); scope it to the composer class — the first textarea in the markup is not the composer")
	}
	if !strings.Contains(js, `<textarea class="compose"`) {
		t.Error(`overlay.js composer textarea must carry class="compose"`)
	}
	if !strings.Contains(js, "$('.compose')") {
		t.Error("overlay.js must select the composer via $('.compose')")
	}
}

// TestOverlayInlineCommentWiring pins the inline-comment feature's
// contact points: the popover exists in the markup, and send() decides
// sendability via composerTextForSend — a raw ui.input.value guard
// would silently break comment-only submits (empty composer, comment
// chips attached).
func TestOverlayInlineCommentWiring(t *testing.T) {
	t.Parallel()
	js := string(overlayJS)
	// A textarea, not an input: the comment must wrap and grow as you
	// type past the popover's width.
	if !strings.Contains(js, `<div class="cpop">`) || !strings.Contains(js, `<textarea class="cpop-in"`) {
		t.Error("overlay.js must carry the comment popover markup (.cpop with a .cpop-in textarea)")
	}
	if !strings.Contains(js, "$('.cpop')") || !strings.Contains(js, "$('.cpop-in')") {
		t.Error("overlay.js must select the comment popover via $('.cpop') / $('.cpop-in')")
	}
	if !strings.Contains(js, "composerTextForSend(ui.input.value, store.chips)") {
		t.Error("send paths must gate on composerTextForSend(ui.input.value, store.chips) so comment-only submits work")
	}
	// Focusing the popover input deactivates the browser's own selection
	// highlight; without the pending mark the selection visibly vanishes
	// the moment the popover opens.
	if !strings.Contains(js, "'clank-pending'") || !strings.Contains(js, "'clank-comment'") {
		t.Error("overlay.js must register both the clank-comment and clank-pending highlights")
	}
	// Chips are the edit surface (clickable text can't work reliably —
	// highlight marks receive no events and ranges die on live reload).
	if !strings.Contains(js, "editChipComment(c, el.getBoundingClientRect())") {
		t.Error("overlay.js chips must open the prefilled comment editor on click")
	}
	// One entry per element within a selection: a re-click deselects
	// (toggle), never duplicates. Other chips may hold the same element.
	if !strings.Contains(js, "draft.elements.findIndex((el) => el.node === hoverEl)") {
		t.Error("overlay.js inspector clicks must dedupe within the pending selection by element node")
	}
	// The pending mark adopts the page's own ::selection color (with the
	// blue fallback), and ⌘C in the focused popover copies the anchor
	// text — both were user-reported papercuts.
	if !strings.Contains(js, "var(--clank-pending-bg") || !strings.Contains(js, "'::selection'") {
		t.Error("overlay.js pending mark must adopt the page's ::selection color via --clank-pending-bg")
	}
	if !strings.Contains(js, "navigator.clipboard.writeText") {
		t.Error("overlay.js popover must bridge ⌘C to copy the anchor text")
	}
	// Confirming a comment must focus the composer after render(), scoped to
	// confirmComment so a refactor that moves the focus call elsewhere can't pass unnoticed.
	ccStart := strings.Index(js, "const confirmComment = () => {")
	if ccStart < 0 {
		t.Fatal("overlay.js confirmComment definition not found")
	}
	ccEnd := strings.Index(js[ccStart:], "};")
	if ccEnd < 0 {
		t.Fatal("overlay.js confirmComment definition not terminated")
	}
	cc := js[ccStart : ccStart+ccEnd]
	renderIdx := strings.Index(cc, "render();")
	focusIdx := strings.Index(cc, "ui.input.focus({ preventScroll: true })")
	if renderIdx < 0 || focusIdx < 0 || focusIdx < renderIdx {
		t.Error("confirmComment must focus the composer after render() so a second Enter sends")
	}
	// Scrolling must reposition the popover along its anchor, not dismiss
	// it — highlight + input surviving a scroll is the point.
	if strings.Contains(js, "window.addEventListener('scroll', () => hideCommentPopover()") {
		t.Error("overlay.js must not dismiss the comment popover on scroll")
	}
	if !strings.Contains(js, "positionCommentPopover(r)") {
		t.Error("overlay.js must reposition the comment popover on scroll")
	}
}

// TestOverlaySelectModeWiring pins the selection affordances: selected
// and attached elements stay outlined after select mode ends
// (repositioned on scroll), the comment input opens when it ends, and
// chips cue their page anchor on hover and while being edited.
func TestOverlaySelectModeWiring(t *testing.T) {
	t.Parallel()
	js := string(overlayJS)
	for _, want := range []string{
		"syncSelectionMarks",
		"repositionSelectionMarks",
		"commentDraftSelection();",
		"hoverChipCue(c)",
		"setHotChip(c)",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("overlay.js select-mode wiring missing %q", want)
		}
	}
}

// TestOverlayChipCueClearedBeforeRerender guards against a stuck hover
// cue: removing a hovered chip node never fires mouseleave, so render()
// rebuilding ui.chips without first clearing the cue leaves a page
// outline (or pending mark) pointing at a chip that no longer exists.
func TestOverlayChipCueClearedBeforeRerender(t *testing.T) {
	t.Parallel()
	js := string(overlayJS)
	if !strings.Contains(js, "clearChipCue();\n    ui.chips.innerHTML = '';") {
		t.Error("overlay.js render() must call clearChipCue() before wiping ui.chips, or a hovered chip's cue outlives its DOM node")
	}
}

// TestOverlaySourceControlWiring pins the shipping surface: the header
// chip sits immediately left of the beta pill, opens the in-box panel,
// and the flows go through sourcecontrol.js request builders (both
// hosted {id} routes and local GitRef routes) with structured error
// codes — no error-string parsing.
func TestOverlaySourceControlWiring(t *testing.T) {
	t.Parallel()
	js := string(overlayJS)
	for _, want := range []string{
		`<button class="scchip`,
		`<div class="sc" style="display:none"></div>`,
		"$('.scchip')",
		"$('.sc')",
		"scRequest(op, scGitRef(), extra)",
		"refreshSourceControl",
		"renderSourceControl",
		"branch_already_has_pr",
		"scStartConnect",
		"mergeInProgressPrompt",
		"prConflictsPrompt",
		"actionLayout(actionsFor(st))",            // ≤2 verbs side by side, 3+ collapse to ⋯
		`node('div', 'sc-menu')`,                  // the overflow menu grows vertically
		`closest('.beta, .scchip, .chat-toggle')`, // header controls must not arm a drag
	} {
		if !strings.Contains(js, want) {
			t.Errorf("overlay.js source-control wiring missing %q", want)
		}
	}
	if !strings.Contains(js, `${ICONS.branch}<span class="sctext"></span></button><a class="beta"`) {
		t.Error("overlay.js source-control chip must sit immediately left of the beta pill")
	}
	if !strings.Contains(js, "from './sourcecontrol.js'") {
		t.Error("overlay.js must import the pure sourcecontrol.js module (node-tested logic stays out of the DOM file)")
	}
}

// TestOverlayResizeWiring pins the edge resize: the top edge (expanded
// chat view only) sets the chat log's height, the side edges (either
// view) set the box width, the top corners drag both axes at once,
// drag math goes through the pure resize.js module, and the sizes
// persist as a durable localStorage preference. The collapsed prompt
// view's height and the composer keep their default content-driven
// sizes.
func TestOverlayResizeWiring(t *testing.T) {
	t.Parallel()
	js := string(overlayJS)
	for _, want := range []string{
		`<div class="rz"`,
		`<div class="rzl"`,
		`<div class="rzr"`,
		`<div class="rznw"`,
		`<div class="rzne"`,
		"$('.rz')",
		"from './resize.js'",
		// The top strip and corners show and arm only while the chat
		// view is expanded.
		".box.expanded .rz { display:block; }",
		".box.expanded .rznw, .box.expanded .rzne { display:block; }",
		// The drag applies pure math, never raw pointer deltas.
		"clampBoxExtra(boxExtraFromDrag(startH, sy, e.clientY), roomH)",
		// The expanded log renders at exactly default + extra, full or
		// empty — a content-fit height snaps ~240px on the first drag
		// pixel whenever the transcript is short (user-reported).
		"height:calc(${CHAT_DEFAULT_MAX}px + var(--dh, 0px))",
		// The transcript window scales with the chosen height.
		"store.msgs.slice(-chatRowCap(boxExtra))",
		// Width flows through the box's --dw custom property.
		"width: calc(${BOX_DEFAULT_WIDTH}px + var(--dw, 0px))",
		// Corners are compass strings carrying both axes.
		"return 'nw'",
		"return 'ne'",
		"grip.includes('n')",
		// A west drag keeps the east edge planted by moving the box,
		// through the drag section's translate helpers so the clamp
		// model's applied-vs-intent split holds (boxpos.js).
		"applyBoxTranslate(startTx - (boxWidthExtra - startW), startTy)",
		"if (wasWest) commitBoxIntent()",
		// A grab over a child's scrollbar keeps scrolling.
		"overScrollbar(e)",
		// Sizes are a durable preference; position stays per tab.
		"localStorage.setItem(BOX_EXTRA_STORAGE_KEY",
		"localStorage.setItem(BOX_WIDTH_STORAGE_KEY",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("overlay.js resize wiring missing %q", want)
		}
	}
	if got := strings.Count(js, "var(--dh, 0px)"); got != 1 {
		t.Errorf("var(--dh, 0px) appears %d times, want exactly 1 (chat log only — not the composer or panels)", got)
	}
}

// TestOverlayAgentSettingsWiring pins the mobile-parity settings surface:
// the footer chip opens a profile/knob editor, and both create and follow-up
// sends carry the staged config rather than silently reverting to Build.
func TestOverlayAgentSettingsWiring(t *testing.T) {
	t.Parallel()
	js := string(overlayJS)
	for _, want := range []string{
		`<div class="settings"`,
		`.settings { margin:4px 0 0; border-top:1px solid #e5e7eb; border-bottom:1px solid #e5e7eb;`,
		`<div class="save-profile"`,
		`class="profile"`,
		"$('.settings')",
		"$('.profile')",
		"loadConfigOptions",
		"saveProfile",
		"const settingsTitle = node('div', 'settings-title')",
		// TODO(ai-review): these assert source fragments, not that the
		// spinner is gated on isLoading or the button on canSetDefault
		// https://github.com/supaclank/clank/pull/265#discussion_r3812108030
		"settingsTitle.append(node('span', 'activity-spinner visible'))",
		"const makeDefault = node('button', 'settings-default', 'Make default')",
		"header.append(makeDefault)",
		"config: createConfig",
		"config: pendingConfig",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("overlay.js agent settings wiring missing %q", want)
		}
	}
	if !strings.Contains(js, `<span class="sp"></span>
    <button class="profile"`) || !strings.Contains(js, `</button>
    <button class="ib mic"`) {
		t.Error("overlay.js profile selector must sit in the right action cluster immediately left of the microphone")
	}
	if strings.Contains(js, `.settings { margin:6px 12px; border:1px solid`) {
		t.Error("overlay.js agent settings must be a full-width flat panel, not a nested card")
	}
	if strings.Contains(js, "Loading agent settings…") {
		t.Error("overlay.js agent settings loading state must stay inline in the title instead of adding a layout-shifting row")
	}
	if strings.Contains(js, "if (canSaveAsNew || canSetDefault)") || strings.Contains(js, "'set-default'") {
		t.Error("overlay.js must keep the default-profile action in the fixed-height settings header, not a conditional footer")
	}
}

// TestOverlaySendClickDerivesFromActivityNotRawAgent guards against a
// regression where the Stop/Send click handler read store.agent alone: once
// aborting flips isBusy true while agent has already moved on from
// thinking/working (INV: server can settle agent before the abort request
// resolves), the button still shows Stop but a click fell through to send(),
// firing a new prompt mid-abort instead of leaving the in-flight abort alone.
func TestOverlaySendClickDerivesFromActivityNotRawAgent(t *testing.T) {
	t.Parallel()
	js := string(overlayJS)
	if !strings.Contains(js, "ui.send.onclick = () => { launcherActivity(store.agent, store.aborting).isBusy ? abort() : send(); };") {
		t.Error("overlay.js send/stop click handler must derive its abort-vs-send branch from launcherActivity(...).isBusy, not a raw store.agent check")
	}
	if strings.Contains(js, "(store.agent === 'thinking' || store.agent === 'working') ? abort() : send();") {
		t.Error("overlay.js must not reintroduce the raw store.agent check on the send/stop click handler")
	}
}

// TestOverlayAcknowledgeLauncherRendersAfterPersist guards against a
// regression where store.launcherCoachmark was cleared inside the
// acknowledgement fetch's .then() but nothing re-rendered afterward: the
// synchronous render() a caller (setBox, coachDismiss.onclick) ran before
// the fetch settled still shows the coachmark, and it stays visually stuck
// until an unrelated store mutation happens to trigger the next render().
func TestOverlayAcknowledgeLauncherRendersAfterPersist(t *testing.T) {
	t.Parallel()
	js := string(overlayJS)
	ackStart := strings.Index(js, "const acknowledgeLauncher = ()")
	if ackStart < 0 {
		t.Fatal("overlay.js acknowledgeLauncher definition not found")
	}
	ackEnd := strings.Index(js[ackStart:], "};")
	if ackEnd < 0 {
		t.Fatal("overlay.js acknowledgeLauncher definition not terminated")
	}
	ack := js[ackStart : ackStart+ackEnd]
	clearIdx := strings.Index(ack, "store.launcherCoachmark = false;")
	renderIdx := strings.Index(ack, "render();")
	if clearIdx < 0 {
		t.Fatal("overlay.js acknowledgeLauncher must clear store.launcherCoachmark once persisted")
	}
	if renderIdx < 0 || renderIdx < clearIdx {
		t.Error("overlay.js acknowledgeLauncher must call render() after clearing store.launcherCoachmark, so the dismissed coachmark disappears as soon as the save succeeds")
	}
}

// TestOverlayHostJoinsTheTopLayer pins the DOM contact points that keep the
// overlay above a guest's top-layer dialog, per the policy in toplayer.js.
func TestOverlayHostJoinsTheTopLayer(t *testing.T) {
	t.Parallel()
	js := string(overlayJS)
	for _, want := range []string{
		// A <dialog popover="manual"> is the only host that can be both
		// non-modal (page stays clickable) and modal (overlay stays
		// clickable under a guest modal) in the top layer.
		`document.createElement(CAN_TOP_LAYER ? 'dialog' : 'div')`,
		`layer.setAttribute('popover', 'manual')`,
		"layer.showModal() : layer.showPopover()",
		// attachShadow rejects <dialog>, so the shadow host stays a div
		// nested inside the top-layer frame.
		"layer.appendChild(host)",
		// ::backdrop is the host's own pseudo-element: unreachable from
		// inside its shadow root, so modal mode needs a document sheet.
		"::backdrop{background:transparent;backdrop-filter:none;}",
		// The UA's dialog cancel would close the host on Escape, taking
		// the overlay off-screen instead of running its dismiss ladder.
		"layer.addEventListener('cancel', (e) => e.preventDefault())",
		// Order in the top layer is promotion order, so the overlay has to
		// notice guest promotions and restack.
		"attributeFilter: ['open']",
		// Restacking mutates the frame's own `open` and fires its own
		// toggle; feeding those back in hung the renderer outright
		// (restack -> event -> restack), so both paths filter self-events.
		"const isOwnRestack = (target) => target === layer;",
		"if (records.every((r) => isOwnRestack(r.target))) return;",
		"if (!isOwnRestack(e.target)) noteTopLayerChange();",
		// Under a guest modal the launcher is inert and receives no pointer
		// events of its own; escalation is driven from window pointermove.
		"window.addEventListener('pointermove'",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("overlay.js top-layer wiring missing %q", want)
		}
	}
	// The old host was a plain div trusting a z-index — the exact thing a
	// top-layer element outranks.
	if strings.Contains(js, "host.style.cssText = 'position:fixed;inset:0;z-index:2147483646;pointer-events:none;';") {
		t.Error("the overlay host must not rely on z-index alone; the top layer outranks it")
	}
}

// TestOverlayTopLayerCloseGuardsAgainstReentrantRestack guards a hang found
// in review: leaveTopLayer()'s layer.close() fires 'close' synchronously,
// and the handler's own applyHostLayer() reopened the layer before the
// outer restack's enterTopLayer() ran, throwing on an already-open layer.
func TestOverlayTopLayerCloseGuardsAgainstReentrantRestack(t *testing.T) {
	t.Parallel()
	js := string(overlayJS)
	if !strings.Contains(js, "let restacking = false;") {
		t.Error("overlay.js must track a restacking flag around leaveTopLayer()'s close()/hidePopover()")
	}
	if !strings.Contains(js, "if (!CAN_TOP_LAYER || restacking || layer.matches(TOP_LAYER_SELECTOR)) return;") {
		t.Error("overlay.js layer 'close' handler must skip reentry while our own leaveTopLayer() is closing it")
	}
}

// TestOverlayTopLayerDiscoveryGuardsUnsupportedPopover guards against a
// SyntaxError: TOP_LAYER_SELECTOR includes ':popover-open', an unrecognized
// pseudo-class on a browser with <dialog> but no Popover API, which throws
// out of document.querySelectorAll/matches instead of using the documented
// plain-div fallback.
func TestOverlayTopLayerDiscoveryGuardsUnsupportedPopover(t *testing.T) {
	t.Parallel()
	js := string(overlayJS)
	noteStart := strings.Index(js, "const noteTopLayerChange = (entranceDue = false) => {")
	if noteStart < 0 {
		t.Fatal("overlay.js noteTopLayerChange definition not found")
	}
	noteEnd := strings.Index(js[noteStart:], "};")
	if noteEnd < 0 {
		t.Fatal("overlay.js noteTopLayerChange definition not terminated")
	}
	note := js[noteStart : noteStart+noteEnd]
	guardIdx := strings.Index(note, "if (!CAN_TOP_LAYER) return;")
	queryIdx := strings.Index(note, "document.querySelectorAll(TOP_LAYER_SELECTOR)")
	if guardIdx < 0 {
		t.Fatal("overlay.js noteTopLayerChange must return early when !CAN_TOP_LAYER")
	}
	if queryIdx < 0 || queryIdx < guardIdx {
		t.Error("overlay.js noteTopLayerChange must guard document.querySelectorAll(TOP_LAYER_SELECTOR) behind the CAN_TOP_LAYER check")
	}
}

// TestOverlayMountDetectsPreexistingGuestTopLayer guards against the
// overlay defaulting to popover mode on mount when a guest modal/popover is
// already open (e.g. an onboarding dialog that shows itself on load): the
// overlay must scan the current top layer before applying its initial mode.
func TestOverlayMountDetectsPreexistingGuestTopLayer(t *testing.T) {
	t.Parallel()
	js := string(overlayJS)
	mountStart := strings.Index(js, "const mount = ()")
	if mountStart < 0 {
		t.Fatal("overlay.js mount definition not found")
	}
	mountEnd := strings.Index(js[mountStart:], "mount();")
	if mountEnd < 0 {
		t.Fatal("overlay.js mount definition not terminated")
	}
	mount := js[mountStart : mountStart+mountEnd]
	noteIdx := strings.Index(mount, "noteTopLayerChange(true);")
	applyIdx := strings.Index(mount, "applyHostLayer(true);")
	if noteIdx < 0 {
		t.Fatal("overlay.js mount() must call noteTopLayerChange() to detect a guest top layer already present")
	}
	if applyIdx < 0 || applyIdx < noteIdx {
		t.Error("overlay.js mount() must call noteTopLayerChange() before applyHostLayer(true)")
	}
}

// TestOverlayMountEntranceSurvivesPreexistingGuestTopLayer guards a
// follow-up bug in the same fix: noteTopLayerChange() defaulted to
// entranceDue=false, so when it detected a guest modal already open it
// applied the restack itself (marking the 'relayered' class that disables
// the entrance animation) and consumed the epoch — mount()'s own
// applyHostLayer(true) call then no-opped (nothing changed since), so the
// launcher's first-paint entrance never played.
func TestOverlayMountEntranceSurvivesPreexistingGuestTopLayer(t *testing.T) {
	t.Parallel()
	js := string(overlayJS)
	if !strings.Contains(js, "const noteTopLayerChange = (entranceDue = false) => {") {
		t.Fatal("overlay.js noteTopLayerChange must accept entranceDue so callers can preserve the entrance animation")
	}
	noteStart := strings.Index(js, "const noteTopLayerChange = (entranceDue = false) => {")
	noteEnd := strings.Index(js[noteStart:], "};")
	if noteEnd < 0 {
		t.Fatal("overlay.js noteTopLayerChange definition not terminated")
	}
	note := js[noteStart : noteStart+noteEnd]
	if !strings.Contains(note, "applyHostLayer(entranceDue);") {
		t.Error("overlay.js noteTopLayerChange must forward entranceDue to applyHostLayer")
	}
}

// TestOverlayFullscreenChangeDoesNotLeakEventIntoEntranceDue pins that the
// fullscreenchange listener wraps noteTopLayerChange, so its Event argument
// can't leak into entranceDue and force-replay the entrance animation.
func TestOverlayFullscreenChangeDoesNotLeakEventIntoEntranceDue(t *testing.T) {
	t.Parallel()
	js := string(overlayJS)
	if strings.Contains(js, "document.addEventListener('fullscreenchange', noteTopLayerChange, true);") {
		t.Error("overlay.js must not pass noteTopLayerChange directly as the fullscreenchange listener — the Event leaks into entranceDue")
	}
	if !strings.Contains(js, "document.addEventListener('fullscreenchange', () => noteTopLayerChange(), true);") {
		t.Error("overlay.js fullscreenchange listener must wrap noteTopLayerChange so entranceDue keeps its false default")
	}
}

// TestOverlayPointerOverOverlayRecomputedWhenGuestPromotes guards a bug
// found in review: pointermove tracking returned early whenever
// foreignTopLayer was false, so a pointer already resting on the launcher
// when a guest modal/popover opened left pointerOverOverlay stale at
// false — the host never escalated to modal until the pointer moved again.
func TestOverlayPointerOverOverlayRecomputedWhenGuestPromotes(t *testing.T) {
	t.Parallel()
	js := string(overlayJS)
	if !strings.Contains(js, "let lastPointer = null;") {
		t.Fatal("overlay.js must track the last pointermove position outside the foreignTopLayer gate")
	}
	pmStart := strings.Index(js, "window.addEventListener('pointermove'")
	if pmStart < 0 {
		t.Fatal("overlay.js pointermove listener not found")
	}
	pmEnd := strings.Index(js[pmStart:], "}, true);")
	if pmEnd < 0 {
		t.Fatal("overlay.js pointermove listener not terminated")
	}
	pointermove := js[pmStart : pmStart+pmEnd]
	trackIdx := strings.Index(pointermove, "lastPointer = { x: e.clientX, y: e.clientY };")
	gateIdx := strings.Index(pointermove, "if (!foreignTopLayer) return;")
	if trackIdx < 0 {
		t.Fatal("overlay.js pointermove listener must record lastPointer unconditionally")
	}
	if gateIdx < 0 || trackIdx > gateIdx {
		t.Error("overlay.js pointermove listener must track lastPointer before the foreignTopLayer early-return")
	}

	noteStart := strings.Index(js, "const noteTopLayerChange = (entranceDue = false) => {")
	if noteStart < 0 {
		t.Fatal("overlay.js noteTopLayerChange definition not found")
	}
	noteEnd := strings.Index(js[noteStart:], "};")
	if noteEnd < 0 {
		t.Fatal("overlay.js noteTopLayerChange definition not terminated")
	}
	note := js[noteStart : noteStart+noteEnd]
	if !strings.Contains(note, "else if (lastPointer) pointerOverOverlay = isPointNearRects(lastPointer, overlayHitRects());") {
		t.Error("overlay.js noteTopLayerChange must recompute pointerOverOverlay from lastPointer when a guest element is newly promoted")
	}
}
