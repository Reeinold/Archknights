package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"arknights-linux-launcher/internal/config"
)

func boolPtr(b bool) *bool { return &b }

func TestProtonRankPrefersFixedBuilds(t *testing.T) {
	found := []protonInstall{
		{Name: "ProtonDriver-Auto"},
		{Name: "Proton - Experimental"},
		{Name: "proton-cachyos-9.0"},
		{Name: "GE-Proton10-4"},
		{Name: "Proton 9.0"},
	}
	sortProtonInstalls(found)
	if found[0].Name != "proton-cachyos-9.0" || found[1].Name != "GE-Proton10-4" {
		t.Fatalf("cachyos and GE-Proton should lead tier 0, got %v", found)
	}
	if found[len(found)-1].Name != "ProtonDriver-Auto" {
		t.Fatalf("dynamic ProtonDriver-Auto must be last, got %v", found)
	}
	if found[2].Name != "Proton - Experimental" {
		t.Fatalf("unexpected order %v", found)
	}
}

func TestCacheKeyIsSafe(t *testing.T) {
	if got := cacheKey("proton:Proton - Experimental/../x"); got != "proton_proton_-_experimental_.._x" {
		t.Fatalf("got %q", got)
	}
	if cacheKey("") != "default" {
		t.Fatal("empty key should map to default")
	}
}

func TestPlanNewsOverlayActions(t *testing.T) {
	now := time.Now()
	const monW, monH = 1920, 1200

	mkWS := func(id int) struct {
		ID int `json:"id"`
	} {
		return struct {
			ID int `json:"id"`
		}{ID: id}
	}

	// 1. Form over fullscreen Arknights with AllowedOverFullscreen=false -> yield game FS + raise Form.
	t.Run("YieldsFSWhenDisallowedOverFullscreen", func(t *testing.T) {
		state := newNewsOverlayState()
		clients := []hyprClient{
			{Address: "0x1", Mapped: true, Visible: boolPtr(true), Class: "steam_proton", Title: "Arknights", Fullscreen: 2, FocusHistoryID: 0, Workspace: mkWS(3)},
			{Address: "0x2", Mapped: true, Visible: boolPtr(false), Class: "steam_proton", Title: "Form", Size: [2]int{960, 520}, AllowedOverFullscreen: false, FocusHistoryID: 1, Workspace: mkWS(3)},
			{Address: "0x3", Mapped: true, Visible: boolPtr(true), Class: "firefox", Title: "Form", Workspace: mkWS(3)},
			{Address: "0x4", Mapped: false, Class: "steam_proton", Title: "Form", Workspace: mkWS(3)},
		}
		acts := planNewsOverlayActions(clients, state, monW, monH, now)
		if len(acts) != 2 {
			t.Fatalf("expected 2 actions (yield + raise), got %+v", acts)
		}
		if acts[0].Kind != actionYieldGameFS || acts[0].Addr != "0x1" {
			t.Fatalf("expected actionYieldGameFS on 0x1, got %+v", acts[0])
		}
		if acts[1].Kind != actionRaiseNews || acts[1].Addr != "0x2" || !acts[1].FirstPass {
			t.Fatalf("expected first-pass actionRaiseNews on 0x2, got %+v", acts[1])
		}
		if state.yieldedGameAddr != "0x1" || state.yieldedGameFS != 2 {
			t.Fatalf("expected yielded state (0x1, 2), got (%q, %d)", state.yieldedGameAddr, state.yieldedGameFS)
		}
	})

	// 2. Form over fullscreen Arknights with AllowedOverFullscreen=true, Visible=true -> raise WITHOUT yielding.
	t.Run("RaisesWithoutYieldWhenAllowedAndVisible", func(t *testing.T) {
		state := newNewsOverlayState()
		clients := []hyprClient{
			{Address: "0x1", Mapped: true, Visible: boolPtr(true), Class: "steam_proton", Title: "Arknights", Fullscreen: 2, FocusHistoryID: 1, Workspace: mkWS(3)},
			{Address: "0x2", Mapped: true, Visible: boolPtr(true), Class: "steam_proton", Title: "Form", Size: [2]int{960, 520}, AllowedOverFullscreen: true, FocusHistoryID: 0, Workspace: mkWS(3)},
		}
		acts := planNewsOverlayActions(clients, state, monW, monH, now)
		if len(acts) != 1 || acts[0].Kind != actionRaiseNews || acts[0].Addr != "0x2" {
			t.Fatalf("expected only actionRaiseNews on 0x2, got %+v", acts)
		}
		if state.yieldedGameAddr != "" {
			t.Fatalf("should not yield game FS when allowed and visible, got %q", state.yieldedGameAddr)
		}
	})

	// 3. Oversized Form (1920x1200) -> resize to 1075x576; normal popup (960x520) -> ResizeW == 0.
	t.Run("ResizesOnlyOversizedOrTinyForm", func(t *testing.T) {
		state := newNewsOverlayState()
		big := []hyprClient{
			{Address: "0x2", Mapped: true, Visible: boolPtr(true), Class: "steam_proton", Title: "Form", Size: [2]int{1920, 1200}, Fullscreen: 2, AllowedOverFullscreen: true, Workspace: mkWS(3)},
		}
		acts := planNewsOverlayActions(big, state, monW, monH, now)
		if len(acts) != 1 || acts[0].ResizeW != 1075 || acts[0].ResizeH != 576 || !acts[0].StripFormFS {
			t.Fatalf("expected resize 1075x576 and StripFormFS=true, got %+v", acts)
		}

		state2 := newNewsOverlayState()
		normal := []hyprClient{
			{Address: "0x3", Mapped: true, Visible: boolPtr(true), Class: "steam_proton", Title: "Form", Size: [2]int{960, 520}, AllowedOverFullscreen: true, Workspace: mkWS(3)},
		}
		acts2 := planNewsOverlayActions(normal, state2, monW, monH, now)
		if len(acts2) != 1 || acts2[0].ResizeW != 0 || acts2[0].ResizeH != 0 || acts2[0].StripFormFS {
			t.Fatalf("expected native popup size kept (ResizeW=0), got %+v", acts2)
		}
	})

	// 4. Focus theft by Arknights (FocusHistoryID=0) while Form open -> re-raises rate-limited.
	t.Run("RecoversFromGameFocusTheftRateLimited", func(t *testing.T) {
		state := newNewsOverlayState()
		clients := []hyprClient{
			{Address: "0x1", Mapped: true, Visible: boolPtr(true), Class: "steam_proton", Title: "Arknights", Fullscreen: 0, FocusHistoryID: 0, Workspace: mkWS(3)},
			{Address: "0x2", Mapped: true, Visible: boolPtr(true), Class: "steam_proton", Title: "Form", Size: [2]int{960, 520}, AllowedOverFullscreen: true, FocusHistoryID: 1, Workspace: mkWS(3)},
		}
		acts := planNewsOverlayActions(clients, state, monW, monH, now)
		if len(acts) != 1 || acts[0].Kind != actionRaiseNews {
			t.Fatalf("expected initial raise, got %+v", acts)
		}
		// Within urgent cooldown (100ms) -> no spam.
		if acts = planNewsOverlayActions(clients, state, monW, monH, now.Add(50*time.Millisecond)); len(acts) != 0 {
			t.Fatalf("expected cooldown suppression, got %+v", acts)
		}
		// After cooldown -> re-raises Form.
		if acts = planNewsOverlayActions(clients, state, monW, monH, now.Add(300*time.Millisecond)); len(acts) != 1 || acts[0].Kind != actionRaiseNews || acts[0].FirstPass {
			t.Fatalf("expected follow-up re-raise on focus theft, got %+v", acts)
		}
	})

	// 5. Form closes/unmaps -> restores Arknights fullscreen (internal=2, client=2) and clears yieldedGameAddr.
	t.Run("RestoresFullscreenWhenFormCloses", func(t *testing.T) {
		state := newNewsOverlayState()
		clientsOpen := []hyprClient{
			{Address: "0x1", Mapped: true, Visible: boolPtr(true), Class: "steam_proton", Title: "Arknights", Fullscreen: 2, FocusHistoryID: 0, Workspace: mkWS(3)},
			{Address: "0x2", Mapped: true, Visible: boolPtr(false), Class: "steam_proton", Title: "Form", AllowedOverFullscreen: false, FocusHistoryID: 1, Workspace: mkWS(3)},
		}
		planNewsOverlayActions(clientsOpen, state, monW, monH, now)
		if state.yieldedGameAddr != "0x1" || state.yieldedGameFS != 2 {
			t.Fatalf("expected yielded state set, got (%q, %d)", state.yieldedGameAddr, state.yieldedGameFS)
		}

		// Form unmaps (still same address in clients, Mapped=false)
		clientsClosed := []hyprClient{
			{Address: "0x1", Mapped: true, Visible: boolPtr(true), Class: "steam_proton", Title: "Arknights", Fullscreen: 0, FocusHistoryID: 0, Workspace: mkWS(3)},
			{Address: "0x2", Mapped: false, Visible: boolPtr(false), Class: "steam_proton", Title: "Form", Workspace: mkWS(3)},
		}
		acts := planNewsOverlayActions(clientsClosed, state, monW, monH, now.Add(time.Second))
		if len(acts) != 1 || acts[0].Kind != actionRestoreGameFS || acts[0].Addr != "0x1" || acts[0].RestoreFS != 2 {
			t.Fatalf("expected actionRestoreGameFS (0x1, fs=2), got %+v", acts)
		}
		if state.yieldedGameAddr != "" || state.yieldedGameFS != 0 {
			t.Fatalf("expected yielded state cleared, got (%q, %d)", state.yieldedGameAddr, state.yieldedGameFS)
		}
		if len(state.handled) != 0 {
			t.Fatalf("expected unmapped Form pruned from handled, got %+v", state.handled)
		}
	})

	// 6. Unrelated workspace focus (ark.FocusHistoryID > 0, form.Visible == true) -> does NOT steal focus.
	t.Run("DoesNotStealFocusFromUnrelatedApps", func(t *testing.T) {
		state := newNewsOverlayState()
		clients := []hyprClient{
			{Address: "0x1", Mapped: true, Visible: boolPtr(true), Class: "steam_proton", Title: "Arknights", Fullscreen: 0, FocusHistoryID: 2, Workspace: mkWS(3)},
			{Address: "0x2", Mapped: true, Visible: boolPtr(true), Floating: true, Class: "steam_proton", Title: "Form", Size: [2]int{960, 520}, AllowedOverFullscreen: true, FocusHistoryID: 1, Workspace: mkWS(3)},
		}
		// Initial pass sees Form once.
		acts := planNewsOverlayActions(clients, state, monW, monH, now)
		if len(acts) != 1 {
			t.Fatalf("expected initial raise, got %+v", acts)
		}
		// Subsequent pass while user is focused in another app (neither ark nor form has FocusHistoryID 0).
		acts = planNewsOverlayActions(clients, state, monW, monH, now.Add(400*time.Millisecond))
		if len(acts) != 0 {
			t.Fatalf("must not steal focus from unrelated app, got %+v", acts)
		}
	})

	// 7. Windowed floating Arknights + Form -> lowers Arknights and recovers within 120ms on focus theft.
	t.Run("WindowedFloatingGameLowersAndRecoversFast", func(t *testing.T) {
		state := newNewsOverlayState()
		clients := []hyprClient{
			{Address: "0x1", Mapped: true, Visible: boolPtr(true), Floating: true, Class: "steam_proton", Title: "Arknights", Fullscreen: 0, FocusHistoryID: 0, Workspace: mkWS(3)},
			{Address: "0x2", Mapped: true, Visible: boolPtr(true), Floating: true, Class: "steam_proton", Title: "Form", Size: [2]int{960, 520}, AllowedOverFullscreen: true, FocusHistoryID: 1, Workspace: mkWS(3)},
		}
		acts := planNewsOverlayActions(clients, state, monW, monH, now)
		if len(acts) != 1 || acts[0].Kind != actionRaiseNews || acts[0].LowerGameAddr != "0x1" {
			t.Fatalf("expected actionRaiseNews with LowerGameAddr=0x1, got %+v", acts)
		}
		// Focus theft recovery triggers at 120ms (urgent cooldown 100ms).
		acts = planNewsOverlayActions(clients, state, monW, monH, now.Add(120*time.Millisecond))
		if len(acts) != 1 || acts[0].Kind != actionRaiseNews || acts[0].LowerGameAddr != "0x1" {
			t.Fatalf("expected urgent recovery at 120ms, got %+v", acts)
		}
	})

	// 8. Closing Form when fullscreen was NOT yielded -> emits actionRefocusGame once only if unfocused.
	t.Run("RefocusesGameOnceAfterWindowedNewsCloses", func(t *testing.T) {
		state := newNewsOverlayState()
		clientsOpen := []hyprClient{
			{Address: "0x1", Mapped: true, Visible: boolPtr(true), Floating: true, Class: "steam_proton", Title: "Arknights", Fullscreen: 0, FocusHistoryID: 1, Workspace: mkWS(3)},
			{Address: "0x2", Mapped: true, Visible: boolPtr(true), Floating: true, Class: "steam_proton", Title: "Form", Size: [2]int{960, 520}, AllowedOverFullscreen: true, FocusHistoryID: 0, Workspace: mkWS(3)},
		}
		planNewsOverlayActions(clientsOpen, state, monW, monH, now)

		clientsClosedUnfocused := []hyprClient{
			{Address: "0x1", Mapped: true, Visible: boolPtr(true), Floating: true, Class: "steam_proton", Title: "Arknights", Fullscreen: 0, FocusHistoryID: 1, Workspace: mkWS(3)},
		}
		acts := planNewsOverlayActions(clientsClosedUnfocused, state, monW, monH, now.Add(time.Second))
		if len(acts) != 1 || acts[0].Kind != actionRefocusGame || acts[0].Addr != "0x1" {
			t.Fatalf("expected actionRefocusGame on 0x1, got %+v", acts)
		}
		// Must not repeat on subsequent checks.
		acts = planNewsOverlayActions(clientsClosedUnfocused, state, monW, monH, now.Add(2*time.Second))
		if len(acts) != 0 {
			t.Fatalf("expected no repeated refocus action, got %+v", acts)
		}

		// When Arknights already has focus (FocusHistoryID: 0), no redundant refocus is emitted.
		state2 := newNewsOverlayState()
		planNewsOverlayActions(clientsOpen, state2, monW, monH, now)
		clientsClosedFocused := []hyprClient{
			{Address: "0x1", Mapped: true, Visible: boolPtr(true), Floating: true, Class: "steam_proton", Title: "Arknights", Fullscreen: 0, FocusHistoryID: 0, Workspace: mkWS(3)},
		}
		if acts = planNewsOverlayActions(clientsClosedFocused, state2, monW, monH, now.Add(time.Second)); len(acts) != 0 {
			t.Fatalf("expected no redundant refocus when game already focused, got %+v", acts)
		}
	})

	// 9. If Form ends up tiled (Floating=false) while Arknights or Form is focused, recover after urgent cooldown.
	t.Run("RecoversIfFormBecomesTiled", func(t *testing.T) {
		state := newNewsOverlayState()
		clientsTiled := []hyprClient{
			{Address: "0x1", Mapped: true, Visible: boolPtr(true), Floating: true, Class: "steam_proton", Title: "Arknights", Fullscreen: 0, FocusHistoryID: 1, Workspace: mkWS(3)},
			{Address: "0x2", Mapped: true, Visible: boolPtr(true), Floating: false, Class: "steam_proton", Title: "Form", Size: [2]int{950, 1071}, AllowedOverFullscreen: true, FocusHistoryID: 0, Workspace: mkWS(3)},
		}
		acts := planNewsOverlayActions(clientsTiled, state, monW, monH, now)
		if len(acts) != 1 || acts[0].Kind != actionRaiseNews || !acts[0].FirstPass {
			t.Fatalf("expected first-pass raise on tiled Form, got %+v", acts)
		}
		// Within urgent cooldown -> suppressed.
		if acts = planNewsOverlayActions(clientsTiled, state, monW, monH, now.Add(50*time.Millisecond)); len(acts) != 0 {
			t.Fatalf("expected cooldown suppression, got %+v", acts)
		}
		// After urgent cooldown -> recovers even though Form has focus (FocusHistoryID=0).
		acts = planNewsOverlayActions(clientsTiled, state, monW, monH, now.Add(150*time.Millisecond))
		if len(acts) != 1 || acts[0].Kind != actionRaiseNews || acts[0].FirstPass {
			t.Fatalf("expected follow-up recovery for tiled Form, got %+v", acts)
		}
	})

	// 10. Older Hyprland (<0.54) JSON omits "visible" (Visible == nil) -> treat mapped & unhidden as visible (no spam).
	t.Run("HandlesMissingVisibleFieldOnOlderHyprland", func(t *testing.T) {
		state := newNewsOverlayState()
		clients := []hyprClient{
			{Address: "0x1", Mapped: true, Hidden: false, Visible: nil, Floating: true, Class: "steam_proton", Title: "Arknights", Fullscreen: 0, FocusHistoryID: 1, Workspace: mkWS(3)},
			{Address: "0x2", Mapped: true, Hidden: false, Visible: nil, Floating: true, Class: "steam_proton", Title: "Form", Size: [2]int{960, 520}, At: [2]int{480, 340}, AllowedOverFullscreen: true, FocusHistoryID: 0, Workspace: mkWS(3)},
		}
		acts := planNewsOverlayActions(clients, state, monW, monH, now)
		if len(acts) != 1 || !acts[0].FirstPass {
			t.Fatalf("expected single initial raise, got %+v", acts)
		}
		// Subsequent check must NOT spam raise due to nil Visible defaulting to false.
		if acts = planNewsOverlayActions(clients, state, monW, monH, now.Add(500*time.Millisecond)); len(acts) != 0 {
			t.Fatalf("expected no spam when Visible is nil (older Hyprland), got %+v", acts)
		}
	})

	// 11. Floating Form stuck at top-left (0,0) -> re-center with exact ForceMove coordinates, then stop once centered.
	t.Run("RecentersFormStuckAtTopLeft", func(t *testing.T) {
		state := newNewsOverlayState()
		clientsTopLeft := []hyprClient{
			{Address: "0x1", Mapped: true, Visible: boolPtr(true), Floating: true, Class: "steam_proton", Title: "Arknights", Fullscreen: 0, FocusHistoryID: 1, Workspace: mkWS(3)},
			{Address: "0x2", Mapped: true, Visible: boolPtr(true), Floating: true, Class: "steam_proton", Title: "Form", Size: [2]int{960, 520}, At: [2]int{0, 0}, AllowedOverFullscreen: true, FocusHistoryID: 0, Workspace: mkWS(3)},
		}
		acts := planNewsOverlayActions(clientsTopLeft, state, monW, monH, now)
		if len(acts) != 1 || !acts[0].ForceMove || acts[0].MoveX != 480 || acts[0].MoveY != 340 {
			t.Fatalf("expected initial forced center (480,340), got %+v", acts)
		}
		// Still stuck at (0,0) after urgent cooldown -> recover again.
		acts = planNewsOverlayActions(clientsTopLeft, state, monW, monH, now.Add(200*time.Millisecond))
		if len(acts) != 1 || acts[0].FirstPass || !acts[0].ForceMove || acts[0].MoveX != 480 || acts[0].MoveY != 340 {
			t.Fatalf("expected follow-up recenter for top-left Form, got %+v", acts)
		}
		// Once centered at (480,340) -> no further actions.
		clientsCentered := []hyprClient{
			clientsTopLeft[0],
			{Address: "0x2", Mapped: true, Visible: boolPtr(true), Floating: true, Class: "steam_proton", Title: "Form", Size: [2]int{960, 520}, At: [2]int{480, 340}, AllowedOverFullscreen: true, FocusHistoryID: 0, Workspace: mkWS(3)},
		}
		if acts = planNewsOverlayActions(clientsCentered, state, monW, monH, now.Add(400*time.Millisecond)); len(acts) != 0 {
			t.Fatalf("expected no spam once Form is centered, got %+v", acts)
		}
	})
}

func TestBuildRaiseNewsCommandsAndRules(t *testing.T) {
	if !strings.Contains(newsRuleSnippet, "float = true") || !strings.Contains(newsRuleSnippet, "fullscreen = false") {
		t.Fatalf("newsRuleSnippet must set float = true and fullscreen = false: %s", newsRuleSnippet)
	}
	if !strings.Contains(newsRuleSnippet, "arknights-news-popup-v5") {
		t.Fatalf("expected updated _v5 news rule name: %s", newsRuleSnippet)
	}

	act := newsOverlayAction{
		Kind:          actionRaiseNews,
		Addr:          "0x2",
		LowerGameAddr: "0x1",
		StripFormFS:   true,
		ResizeW:       1075,
		ResizeH:       576,
		ForceMove:     true,
		MoveX:         422,
		MoveY:         312,
		FirstPass:     true,
	}

	cmds := buildRaiseNewsCommands(act)
	joined := strings.Join(cmds, "\n")
	if strings.Contains(joined, "float({ action = 'set'") {
		t.Fatalf("must NEVER pass action = 'set' to hl.dsp.window.float (silently toggles!): %s", joined)
	}
	fsIdx, floatIdx, resizeIdx, centerIdx, moveIdx := -1, -1, -1, -1, -1
	for i, c := range cmds {
		if strings.Contains(c, "fullscreen_state({ internal = 0, client = 0, action = 'set'") {
			fsIdx = i
		}
		if strings.Contains(c, "hl.dsp.window.float({ action = 'enable'") {
			floatIdx = i
		}
		if strings.Contains(c, "hl.dsp.window.resize({ x = 1075, y = 576, relative = false") {
			resizeIdx = i
		}
		if strings.Contains(c, "hl.dsp.window.center(") {
			centerIdx = i
		}
		if strings.Contains(c, "hl.dsp.window.move({ x = 422, y = 312, relative = false") {
			moveIdx = i
		}
	}
	if fsIdx < 0 || floatIdx < 0 || resizeIdx < 0 || centerIdx < 0 || moveIdx < 0 {
		t.Fatalf("missing expected commands (fs=%d float=%d resize=%d center=%d move=%d): %s", fsIdx, floatIdx, resizeIdx, centerIdx, moveIdx, joined)
	}
	if fsIdx >= floatIdx {
		t.Fatalf("fullscreen_state (%d) must run before window.float (%d): %s", fsIdx, floatIdx, joined)
	}
	if moveIdx <= centerIdx {
		t.Fatalf("window.move (%d) must run after window.center (%d): %s", moveIdx, centerIdx, joined)
	}

	// Classic Hyprland (<0.57) rules & dispatcher path
	rules := classicHyprRulesBatch()
	if !strings.Contains(rules, "keyword windowrulev2 float,") || !strings.Contains(rules, "syncfullscreen 0,") {
		t.Fatalf("unexpected classicHyprRulesBatch: %s", rules)
	}
	cc := buildRaiseNewsCommandsClassic(act)
	cJoined := strings.Join(cc, "\n")
	cFS, cFloat, cResize, cCenter, cMove, cTop, cBring := -1, -1, -1, -1, -1, -1, -1
	for i, c := range cc {
		switch {
		case strings.Contains(c, "fullscreenstate 0 0"):
			cFS = i
		case strings.Contains(c, "setfloating address:0x2"):
			cFloat = i
		case strings.Contains(c, "resizewindowpixel exact 1075 576,address:0x2"):
			cResize = i
		case c == "dispatch centerwindow":
			cCenter = i
		case strings.Contains(c, "movewindowpixel exact 422 312,address:0x2"):
			cMove = i
		case strings.Contains(c, "alterzorder top,address:0x2"):
			cTop = i
		case c == "dispatch bringactivetotop":
			cBring = i
		}
	}
	if cFS < 0 || cFloat < 0 || cResize < 0 || cCenter < 0 || cMove < 0 || cTop < 0 || cBring < 0 {
		t.Fatalf("missing expected classic commands: %s", cJoined)
	}
	if cFS >= cFloat {
		t.Fatalf("classic fullscreenstate (%d) must run before setfloating (%d): %s", cFS, cFloat, cJoined)
	}
	if cMove <= cCenter {
		t.Fatalf("classic movewindowpixel (%d) must run after centerwindow (%d): %s", cMove, cCenter, cJoined)
	}
}

func TestBuildPerfPresetEnvAcrossHardware(t *testing.T) {
	toMap := func(kvs []string) map[string]string {
		m := map[string]string{}
		for _, kv := range kvs {
			if k, v, ok := strings.Cut(kv, "="); ok {
				m[k] = v
			}
		}
		return m
	}

	// AMD-only, 16 threads, /dev/ntsync present (matches user's Ryzen 7 255 / Radeon 780M)
	amd := toMap(buildPerfPresetEnv(gpuVendors{HasAMD: true}, 16, true, t.TempDir(), "proton:exp"))
	if amd["AMD_VULKAN_ICD"] != "RADV" || amd["RADV_PERFTEST"] != "gpl" {
		t.Fatalf("AMD should enable RADV GPL, got %v", amd)
	}
	if amd["PROTON_HIDE_NVIDIA_GPU"] != "1" || amd["PROTON_USE_NTSYNC"] != "1" {
		t.Fatalf("AMD+ntsync flags missing: %v", amd)
	}
	if !strings.Contains(amd["DXVK_CONFIG"], "numCompilerThreads=2") || !strings.Contains(amd["DXVK_CONFIG"], "maxFrameLatency=2") {
		t.Fatalf("unexpected AMD DXVK_CONFIG: %q", amd["DXVK_CONFIG"])
	}
	if !strings.Contains(amd["DXVK_CONFIG"], "dxvk.enableGraphicsPipelineLibrary=True") || strings.Contains(amd["DXVK_CONFIG"], "enableGraphicsPipelineLibrary=Auto") {
		t.Fatalf("DXVK GPL must use True (avoids background re-optimization spikes on CPU-bound Arknights): %q", amd["DXVK_CONFIG"])
	}
	if !strings.Contains(amd["DXVK_CONFIG"], "dxvk.enableMemoryDefrag=False") || strings.Contains(amd["DXVK_CONFIG"], "enableMemoryDefrag=Auto") {
		t.Fatalf("expected dxvk.enableMemoryDefrag=False (not Auto) in DXVK_CONFIG: %q", amd["DXVK_CONFIG"])
	}
	if strings.Contains(amd["DXVK_CONFIG"], "maxFrameRate") || strings.Contains(amd["DXVK_CONFIG"], "syncInterval") {
		t.Fatalf("DXVK_CONFIG must not force maxFrameRate or syncInterval: %q", amd["DXVK_CONFIG"])
	}
	if _, ok := amd["MESA_VK_WSI_PRESENT_MODE"]; ok {
		t.Fatalf("must not force MESA_VK_WSI_PRESENT_MODE (VSync): %v", amd)
	}
	if amd["WINEDEBUG"] != "-all" || amd["DXVK_LOG_LEVEL"] != "none" {
		t.Fatalf("expected low-overhead logging defaults (WINEDEBUG=-all, DXVK_LOG_LEVEL=none), got %q / %q", amd["WINEDEBUG"], amd["DXVK_LOG_LEVEL"])
	}
	if amd["WINE_LARGE_ADDRESS_AWARE"] != "1" || amd["PULSE_LATENCY_MSEC"] != "60" {
		t.Fatalf("expected WINE_LARGE_ADDRESS_AWARE=1 and PULSE_LATENCY_MSEC=60, got %q / %q", amd["WINE_LARGE_ADDRESS_AWARE"], amd["PULSE_LATENCY_MSEC"])
	}
	if _, ok := amd["__GL_SHADER_DISK_CACHE"]; ok {
		t.Fatalf("AMD must not set NVIDIA __GL_SHADER_DISK_CACHE: %v", amd)
	}
	if _, ok := amd["__GL_THREADED_OPTIMIZATIONS"]; ok {
		t.Fatalf("AMD must not set NVIDIA __GL_THREADED_OPTIMIZATIONS: %v", amd)
	}

	// NVIDIA-only, 8 threads, no /dev/ntsync
	nv := toMap(buildPerfPresetEnv(gpuVendors{HasNVIDIA: true}, 8, false, t.TempDir(), "proton:exp"))
	if _, ok := nv["AMD_VULKAN_ICD"]; ok {
		t.Fatalf("NVIDIA must not set AMD_VULKAN_ICD: %v", nv)
	}
	if _, ok := nv["RADV_PERFTEST"]; ok {
		t.Fatalf("NVIDIA must not set RADV_PERFTEST: %v", nv)
	}
	if _, ok := nv["PROTON_HIDE_NVIDIA_GPU"]; ok {
		t.Fatalf("NVIDIA must not set PROTON_HIDE_NVIDIA_GPU: %v", nv)
	}
	if _, ok := nv["PROTON_USE_NTSYNC"]; ok {
		t.Fatalf("no ntsync must not set PROTON_USE_NTSYNC: %v", nv)
	}
	if nv["__GL_SHADER_DISK_CACHE_PATH"] == "" || nv["__GL_SHADER_DISK_CACHE"] != "1" || nv["__GL_SHADER_DISK_CACHE_SKIP_CLEANUP"] != "1" {
		t.Fatalf("NVIDIA should set __GL_SHADER_DISK_CACHE vars: %v", nv)
	}
	if _, ok := nv["__GL_THREADED_OPTIMIZATIONS"]; ok {
		t.Fatalf("NVIDIA DXVK/Vulkan preset must not set OpenGL-only __GL_THREADED_OPTIMIZATIONS: %v", nv)
	}
	if !strings.Contains(nv["DXVK_CONFIG"], "numCompilerThreads=1") || !strings.Contains(nv["DXVK_CONFIG"], "enableGraphicsPipelineLibrary=True") {
		t.Fatalf("8T CPU NVIDIA DXVK_CONFIG unexpected: %q", nv["DXVK_CONFIG"])
	}

	// Intel-only, 4 threads, /dev/ntsync present
	intel := toMap(buildPerfPresetEnv(gpuVendors{HasIntel: true}, 4, true, t.TempDir(), "proton:exp"))
	if _, ok := intel["AMD_VULKAN_ICD"]; ok {
		t.Fatalf("Intel must not set AMD_VULKAN_ICD: %v", intel)
	}
	if intel["PROTON_HIDE_NVIDIA_GPU"] != "1" || intel["PROTON_USE_NTSYNC"] != "1" {
		t.Fatalf("Intel+ntsync flags unexpected: %v", intel)
	}
	if _, ok := intel["__GL_SHADER_DISK_CACHE"]; ok {
		t.Fatalf("Intel must not set NVIDIA __GL_SHADER_DISK_CACHE: %v", intel)
	}
	if _, ok := intel["__GL_THREADED_OPTIMIZATIONS"]; ok {
		t.Fatalf("Intel must not set NVIDIA __GL_THREADED_OPTIMIZATIONS: %v", intel)
	}
	if !strings.Contains(intel["DXVK_CONFIG"], "numCompilerThreads=1") {
		t.Fatalf("4T CPU should use numCompilerThreads=1: %q", intel["DXVK_CONFIG"])
	}

	// Hybrid AMD + NVIDIA laptop with empty winePrefix (no cache dir env vars, NVIDIA must stay visible)
	hybrid := toMap(buildPerfPresetEnv(gpuVendors{HasAMD: true, HasNVIDIA: true}, 16, true, "", "proton:exp"))
	if _, ok := hybrid["PROTON_HIDE_NVIDIA_GPU"]; ok {
		t.Fatalf("hybrid AMD+NVIDIA must not hide NVIDIA GPU: %v", hybrid)
	}
	if hybrid["__GL_SHADER_DISK_CACHE"] != "1" || hybrid["AMD_VULKAN_ICD"] != "RADV" {
		t.Fatalf("hybrid AMD+NVIDIA missing expected vendor tuning: %v", hybrid)
	}
	if _, ok := hybrid["__GL_THREADED_OPTIMIZATIONS"]; ok {
		t.Fatalf("hybrid AMD+NVIDIA must not set OpenGL-only __GL_THREADED_OPTIMIZATIONS: %v", hybrid)
	}
	for _, pathVar := range []string{"DXVK_STATE_CACHE_PATH", "VKD3D_SHADER_CACHE_PATH", "MESA_SHADER_CACHE_DIR", "__GL_SHADER_DISK_CACHE_PATH"} {
		if _, ok := hybrid[pathVar]; ok {
			t.Fatalf("empty winePrefix must not emit %s: %v", pathVar, hybrid)
		}
	}

	// Vendor hex parser
	var parsed gpuVendors
	parseGPUVendorHex("0x1002\n", &parsed)
	parseGPUVendorHex("0x10DE", &parsed)
	parseGPUVendorHex("0x8086", &parsed)
	if !parsed.HasAMD || !parsed.HasNVIDIA || !parsed.HasIntel {
		t.Fatalf("parseGPUVendorHex failed: %+v", parsed)
	}
}

func TestSanitizeEnvStripsFreezeTriggers(t *testing.T) {
	base := []string{
		"PATH=/usr/bin",
		"ENABLE_LAYER_MESA_ANTI_LAG=1",
		"DXVK_LATENCY_SLEEP=1",
		"MESA_VK_WSI_PRESENT_MODE=mailbox",
		"DXVK_CONFIG=dxgi.syncInterval=0",
		"PROTON_LOG=1",
		"HOME=/home/user",
	}
	got := sanitizeEnv(base,
		"ENABLE_LAYER_MESA_ANTI_LAG",
		"DXVK_LATENCY_SLEEP",
		"MESA_VK_WSI_PRESENT_MODE",
		"DXVK_CONFIG",
		"PROTON_LOG",
	)
	joined := strings.Join(got, "\n")
	for _, forbidden := range []string{"ENABLE_LAYER_MESA_ANTI_LAG", "DXVK_LATENCY_SLEEP", "MESA_VK_WSI_PRESENT_MODE", "DXVK_CONFIG", "PROTON_LOG"} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("expected %s to be stripped, got:\n%s", forbidden, joined)
		}
	}
	if !strings.Contains(joined, "PATH=/usr/bin") || !strings.Contains(joined, "HOME=/home/user") {
		t.Fatalf("expected normal env vars preserved, got:\n%s", joined)
	}
}

func TestSetEnvVarsDeduplicatesAndOverrides(t *testing.T) {
	base := []string{
		"PATH=/usr/bin",
		"DXVK_FRAME_RATE=60",
		"MESA_VK_WSI_PRESENT_MODE=mailbox",
		"DXVK_CONFIG=dxgi.syncInterval=0;d3d9.presentInterval=0",
		"HOME=/home/user",
	}
	got := setEnvVars(base,
		"DXVK_FRAME_RATE=0",
		"DXVK_CONFIG=dxgi.maxFrameLatency=2;dxgi.maxFrameRate=120;dxvk.enableGraphicsPipelineLibrary=True;dxvk.numCompilerThreads=4",
		"DXVK_GPLASYNCCACHE=1",
	)
	counts := map[string]int{}
	vals := map[string]string{}
	for _, kv := range got {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		counts[k]++
		vals[k] = v
	}
	for k, n := range counts {
		if n != 1 {
			t.Fatalf("expected exactly 1 entry for %s, got %d (%v)", k, n, got)
		}
	}
	if vals["MESA_VK_WSI_PRESENT_MODE"] != "mailbox" {
		t.Fatalf("expected existing mailbox untouched by setEnvVars, got %q", vals["MESA_VK_WSI_PRESENT_MODE"])
	}
	if vals["DXVK_FRAME_RATE"] != "0" {
		t.Fatalf("expected 0, got %q", vals["DXVK_FRAME_RATE"])
	}
	if !strings.Contains(vals["DXVK_CONFIG"], "dxgi.maxFrameLatency=2") || !strings.Contains(vals["DXVK_CONFIG"], "dxgi.maxFrameRate=120") || !strings.Contains(vals["DXVK_CONFIG"], "numCompilerThreads=4") || strings.Contains(vals["DXVK_CONFIG"], "syncInterval") {
		t.Fatalf("unexpected DXVK_CONFIG: %q", vals["DXVK_CONFIG"])
	}
	if vals["DXVK_GPLASYNCCACHE"] != "1" || vals["PATH"] != "/usr/bin" || vals["HOME"] != "/home/user" {
		t.Fatalf("unexpected env values: %v", vals)
	}
}

func TestFindWineserverAndPrefixDir(t *testing.T) {
	root := t.TempDir()
	wsDir := filepath.Join(root, "files", "bin")
	if err := os.MkdirAll(wsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	wsPath := filepath.Join(wsDir, "wineserver")
	if err := os.WriteFile(wsPath, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	got := findWineserver(&RunnerOption{Kind: "proton", ProtonPath: root})
	if got != wsPath {
		t.Fatalf("got wineserver %q, want %q", got, wsPath)
	}

	pfxRoot := t.TempDir()
	if resolveWinePrefixDir(pfxRoot) != pfxRoot {
		t.Fatalf("expected raw prefix when pfx subdir missing")
	}
	pfxSub := filepath.Join(pfxRoot, "pfx")
	if err := os.MkdirAll(pfxSub, 0o755); err != nil {
		t.Fatal(err)
	}
	if resolveWinePrefixDir(pfxRoot) != pfxSub {
		t.Fatalf("expected pfx subdir when present")
	}
}

func TestIsRelevantHyprEvent(t *testing.T) {
	if !isRelevantHyprEvent("openwindow>>5617,5,steam_proton,Form") {
		t.Fatal("expected steam_proton Form openwindow to be relevant")
	}
	if !isRelevantHyprEvent("windowtitlev2>>5617,Form") {
		t.Fatal("expected Form windowtitlev2 to be relevant")
	}
	if !isRelevantHyprEvent("fullscreen>>1") {
		t.Fatal("expected fullscreen>>1 to be relevant")
	}
	if isRelevantHyprEvent("activewindow>>kitty,bash") {
		t.Fatal("non-game activewindow should be ignored")
	}
}

func TestAppendEnvPreloadAndEnsureNetGuard(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	soPath := "/tmp/libak_net_guard.so"
	e1 := appendEnvPreload([]string{"PATH=/usr/bin"}, soPath)
	if !strings.Contains(strings.Join(e1, "\n"), "LD_PRELOAD="+soPath) {
		t.Fatalf("expected LD_PRELOAD added, got %v", e1)
	}
	e2 := appendEnvPreload([]string{"LD_PRELOAD=/usr/lib/foo.so"}, soPath)
	if !strings.Contains(strings.Join(e2, "\n"), "LD_PRELOAD="+soPath+":/usr/lib/foo.so") {
		t.Fatalf("expected LD_PRELOAD prepended, got %v", e2)
	}
	// Idempotent
	e3 := appendEnvPreload(e2, soPath)
	if strings.Count(strings.Join(e3, "\n"), soPath) != 1 {
		t.Fatalf("expected idempotent LD_PRELOAD, got %v", e3)
	}

	// Ensure embedded NetGuard DSO can be extracted and exists
	gotPath := ensureNetGuard()
	if gotPath == "" {
		t.Fatal("ensureNetGuard returned empty path")
	}
	if _, err := os.Stat(gotPath); err != nil {
		t.Fatalf("expected netguard library on disk: %v", err)
	}
}

func TestApplyExtraEnvMergesCompositeVars(t *testing.T) {
	base := []string{
		"PATH=/usr/bin",
		"DXVK_CONFIG=dxgi.maxFrameLatency=3;dxvk.enableGraphicsPipelineLibrary=Auto;dxvk.enableMemoryDefrag=Auto;dxvk.numCompilerThreads=4",
		"LD_PRELOAD=/home/u/.local/share/arknights-linux-launcher/libak_net_guard.so",
		"PULSE_LATENCY_MSEC=60",
	}
	got := applyExtraEnv(base, map[string]string{
		"DXVK_CONFIG":        "dxgi.maxFrameLatency=1;dxvk.hud=fps",
		"LD_PRELOAD":         "/usr/lib/libcustom.so:/home/u/.local/share/arknights-linux-launcher/libak_net_guard.so",
		"PULSE_LATENCY_MSEC": "90",
		"  ":                 "ignored",
	})
	vals := map[string]string{}
	for _, kv := range got {
		if k, v, ok := strings.Cut(kv, "="); ok {
			vals[k] = v
		}
	}
	wantDXVK := "dxgi.maxFrameLatency=3;dxvk.enableGraphicsPipelineLibrary=Auto;dxvk.enableMemoryDefrag=Auto;dxvk.numCompilerThreads=4;dxgi.maxFrameLatency=1;dxvk.hud=fps"
	if vals["DXVK_CONFIG"] != wantDXVK {
		t.Fatalf("DXVK_CONFIG = %q, want %q", vals["DXVK_CONFIG"], wantDXVK)
	}
	if !strings.Contains(vals["LD_PRELOAD"], "libak_net_guard.so") || !strings.Contains(vals["LD_PRELOAD"], "/usr/lib/libcustom.so") {
		t.Fatalf("LD_PRELOAD must preserve NetGuard and merge custom lib, got %q", vals["LD_PRELOAD"])
	}
	if strings.Count(vals["LD_PRELOAD"], "libak_net_guard.so") != 1 {
		t.Fatalf("LD_PRELOAD must not duplicate NetGuard, got %q", vals["LD_PRELOAD"])
	}
	if vals["PULSE_LATENCY_MSEC"] != "90" {
		t.Fatalf("ExtraEnv should override scalar PULSE_LATENCY_MSEC, got %q", vals["PULSE_LATENCY_MSEC"])
	}

	// Explicit empty value allows user opt-out of composite vars
	cleared := applyExtraEnv(base, map[string]string{"DXVK_CONFIG": "", "LD_PRELOAD": ""})
	cVals := map[string]string{}
	for _, kv := range cleared {
		if k, v, ok := strings.Cut(kv, "="); ok {
			cVals[k] = v
		}
	}
	if cVals["DXVK_CONFIG"] != "" || cVals["LD_PRELOAD"] != "" {
		t.Fatalf("explicit empty ExtraEnv values should clear composite vars, got %v", cVals)
	}
}

func TestBuildUnityPerfArgs(t *testing.T) {
	cases := []struct {
		cpus        int
		wantWorkers string
	}{
		{-4, "2"},
		{0, "2"},
		{1, "1"},
		{2, "1"},
		{4, "2"},
		{8, "4"},
		{12, "6"},
		{16, "6"},
		{32, "6"},
	}
	hasArgPair := func(args []string, key, val string) bool {
		for i := 0; i+1 < len(args); i++ {
			if args[i] == key && args[i+1] == val {
				return true
			}
		}
		return false
	}

	for _, tc := range cases {
		got := buildUnityPerfArgs(tc.cpus, nil)
		joined := strings.Join(got, " ")
		if strings.Contains(joined, "-job-worker-count=") {
			t.Fatalf("cpus=%d: -job-worker-count must use space-separated two-token syntax, not '=', got %v", tc.cpus, got)
		}
		if strings.Contains(joined, "-memorysetup-") && strings.Contains(joined, "=") {
			t.Fatalf("cpus=%d: -memorysetup-* flags must use space-separated two-token syntax, not '=', got %v", tc.cpus, got)
		}
		if !hasArgPair(got, "-job-worker-count", tc.wantWorkers) {
			t.Fatalf("cpus=%d: expected [-job-worker-count %s] in %v", tc.cpus, tc.wantWorkers, got)
		}
		for _, req := range [][2]string{
			{"-memorysetup-bucket-allocator-block-size", "8388608"},
			{"-memorysetup-bucket-allocator-block-count", "12"},
			{"-memorysetup-temp-allocator-size-main", "16777216"},
			{"-memorysetup-temp-allocator-size-preload-manager", "16777216"},
			{"-memorysetup-temp-allocator-size-gfx", "1048576"},
			{"-memorysetup-cache-allocator-block-size", "33554432"},
			{"-memorysetup-typetree-allocator-block-size", "16777216"},
			{"-memorysetup-main-allocator-block-size", "33554432"},
			{"-memorysetup-thread-allocator-block-size", "33554432"},
			{"-memorysetup-job-temp-allocator-block-size", "8388608"},
			{"-memorysetup-job-temp-allocator-block-size-background", "8388608"},
			{"-gc-max-time-slice", "2"},
		} {
			if !hasArgPair(got, req[0], req[1]) {
				t.Fatalf("cpus=%d: missing [%s %s] in %v", tc.cpus, req[0], req[1], got)
			}
		}
	}

	// Low-RAM (<8 GiB) systems must use conservative allocator sizes to prevent OOM pressure
	lowRAMArgs := buildUnityPerfArgsForSystem(8, 4<<30, nil)
	for _, wantLow := range [][2]string{
		{"-memorysetup-bucket-allocator-block-size", "4194304"},
		{"-memorysetup-bucket-allocator-block-count", "4"},
		{"-memorysetup-temp-allocator-size-main", "8388608"},
		{"-memorysetup-temp-allocator-size-preload-manager", "4194304"},
		{"-memorysetup-cache-allocator-block-size", "8388608"},
		{"-memorysetup-main-allocator-block-size", "16777216"},
		{"-memorysetup-job-temp-allocator-block-size", "4194304"},
		{"-memorysetup-job-temp-allocator-block-size-background", "4194304"},
		{"-gc-max-time-slice", "2"},
	} {
		if !hasArgPair(lowRAMArgs, wantLow[0], wantLow[1]) {
			t.Fatalf("4 GiB low-RAM profile missing [%s %s] in %v", wantLow[0], wantLow[1], lowRAMArgs)
		}
	}

	// Must preserve existing args without mutating caller slice or duplicating overridden keys
	orig := []string{
		"--custom",
		"-job-worker-count", "4",
		"-gc-max-time-slice", "4",
		"-memorysetup-bucket-allocator-block-size", "4194304",
		"-MemorySetup-Cache-Allocator-Block-Size = 33554432",
	}
	origCopy := append([]string(nil), orig...)
	got := buildUnityPerfArgs(16, orig)
	if strings.Join(orig, " ") != strings.Join(origCopy, " ") {
		t.Fatalf("caller slice mutated: %v", orig)
	}
	joined := strings.Join(got, " ")
	if strings.Count(joined, "job-worker-count") != 1 || !hasArgPair(got, "-job-worker-count", "4") {
		t.Fatalf("existing -job-worker-count should not be duplicated: %v", got)
	}
	if strings.Count(joined, "gc-max-time-slice") != 1 || !hasArgPair(got, "-gc-max-time-slice", "4") {
		t.Fatalf("existing -gc-max-time-slice should not be duplicated: %v", got)
	}
	if strings.Count(joined, "memorysetup-bucket-allocator-block-size") != 1 {
		t.Fatalf("existing space-style bucket block size should not be duplicated: %v", got)
	}
	if strings.Count(strings.ToLower(joined), "memorysetup-cache-allocator-block-size") != 1 {
		t.Fatalf("existing case/spaced cache block size should not be duplicated: %v", got)
	}
}

func TestAnalyzeUnityPlayerLog(t *testing.T) {
	if st := analyzeUnityPlayerLog(""); st != (unityPlayerLogStats{}) {
		t.Fatalf("expected zero stats for empty log, got %+v", st)
	}

	// Realistic Windows CRLF Player.log snippet where Unity repeats [ALLOC_BUCKET] under multiple Dual Thread Allocators
	sample := strings.Join([]string{
		"Unloading 7 Unused Serialized files (Serialized files now loaded: 76)\r",
		"Total: 428.003000 ms (FindLiveObjects: 21.1 ms CreateObjectMapping: 11.2 ms MarkObjects: 395.410600 ms  DeleteObjects: 0.2 ms)\r",
		"Total: 598.744300 ms (FindLiveObjects: 5.3 ms CreateObjectMapping: 4.2 ms MarkObjects: 573.565100 ms  DeleteObjects: 15.5 ms)\r",
		"[ALLOC_TEMP_MAIN]\r",
		"  Initial Block Size 4.0 MB\r",
		"  Peak Allocated Bytes 8.0 MB\r",
		"  Overflow Count 17\r",
		"[ALLOC_TEMP_Loading.PreloadManager]\r",
		"  Initial Block Size 256.0 KB\r",
		"  Overflow Count 1389\r",
		"[ALLOC_TEMP_Background Job.Worker 0]\r",
		"[ALLOC_TEMP_Job.Worker 0]\r",
		"[ALLOC_TEMP_Job.Worker 1]\r",
		"[ALLOC_TEMP_Job.Worker 2]\r",
		"[ALLOC_DEFAULT] Dual Thread Allocator\r",
		"    [ALLOC_BUCKET]\r",
		"      Large Block size 4.0 MB\r",
		"      Used Block count 2\r",
		"      Failed Allocations. Bucket layout:\r",
		"        16B: 6 Subsections = 6144 buckets. Failed count: 1000\r",
		"        32B: 35 Subsections = 17920 buckets. Failed count: 2500\r",
		"[ALLOC_TEMP_JOB_ASYNC (Background)]\r",
		"  Initial Block Size 1.0 MB\r",
		"  Used Block Count 11\r",
		"[ALLOC_GFX] Dual Thread Allocator\r",
		"    [ALLOC_BUCKET]\r",
		"      Large Block size 4.0 MB\r",
		"      Used Block count 2\r",
		"      Failed Allocations. Bucket layout:\r",
		"        16B: 6 Subsections = 6144 buckets. Failed count: 1000\r",
		"        32B: 35 Subsections = 17920 buckets. Failed count: 2500\r",
		"[ALLOC_CACHEOBJECTS_MAIN]\r",
		"  Requested Block Size 4.0 MB\r",
		"  Peak Block count 16\r",
		"[ALLOC_CACHEOBJECTS_THREAD]\r",
		"  Peak Block count 24\r",
		"[ALLOC_TYPETREE_MAIN]\r",
		"  Peak Block count 8\r",
	}, "\n")

	st := analyzeUnityPlayerLog(sample)
	if st.BucketFailedTotal != 3500 {
		t.Fatalf("BucketFailedTotal = %d, want 3500 (must not double-count repeated [ALLOC_BUCKET] sections)", st.BucketFailedTotal)
	}
	if st.BucketBlockSize != "4.0 MB" || st.BucketUsedBlocks != 2 || st.TempMainInitSize != "4.0 MB" || st.TempPreloadInitSize != "256.0 KB" || st.CacheMainBlockSize != "4.0 MB" {
		t.Fatalf("unexpected block sizes: %+v", st)
	}
	if st.JobWorkerCount != 3 {
		t.Fatalf("JobWorkerCount = %d, want 3 (must exclude Background Job.Worker)", st.JobWorkerCount)
	}
	if st.TempMainOverflows != 17 || st.TempPreloadOverflows != 1389 {
		t.Fatalf("unexpected temp overflows: %+v", st)
	}
	if st.CacheMainPeakBlocks != 16 || st.CacheThreadPeakBlocks != 24 || st.TypeTreePeakBlocks != 8 || st.JobAsyncUsedBlocks != 11 {
		t.Fatalf("unexpected cache/typetree/async-job block stats: %+v", st)
	}
	if st.PeakUnloadMS < 598.7 || st.PeakUnloadMS > 598.8 || st.PeakMarkObjectsMS < 573.5 || st.PeakMarkObjectsMS > 573.6 {
		t.Fatalf("unexpected peak GC/Unload stats: %+v", st)
	}

	// Verify readTailBytes trims partial leading lines cleanly when seeking past start
	tmpFile := filepath.Join(t.TempDir(), "tail.log")
	if err := os.WriteFile(tmpFile, []byte("aaaa-cut-prefix\nline-two\nline-three\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tail, err := readTailBytes(tmpFile, 25)
	if err != nil {
		t.Fatal(err)
	}
	if tail != "line-two\nline-three\n" {
		t.Fatalf("unexpected tail after partial-line trim: %q", tail)
	}

	// Verify readPreviousPlayerLogSummary picks the NEWEST Player.log across multiple Wine/Proton user dirs
	pfx := t.TempDir()
	oldAppDir := filepath.Join(pfx, "pfx", "drive_c", "users", "alice", "AppData", "LocalLow", "Yostar", "Arknights_EN")
	appDir := filepath.Join(pfx, "pfx", "drive_c", "users", "steamuser", "AppData", "LocalLow", "Yostar", "Arknights_EN")
	if err := os.MkdirAll(oldAppDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	oldLogPath := filepath.Join(oldAppDir, "Player.log")
	newLogPath := filepath.Join(appDir, "Player.log")
	if err := os.WriteFile(oldLogPath, []byte("[ALLOC_TEMP_MAIN]\nOverflow Count 999\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-2 * time.Hour)
	_ = os.Chtimes(oldLogPath, oldTime, oldTime)
	if err := os.WriteFile(newLogPath, []byte(sample), 0o644); err != nil {
		t.Fatal(err)
	}
	summary := readPreviousPlayerLogSummary(pfx)
	for _, want := range []string{
		"peak GC/Unload=598.7ms",
		"MarkObjects=573.6ms",
		"jobWorkers=3",
		"bucketBlock=4.0 MBx2 (failed=3500)",
		"tempMain=4.0 MB (overflow=17)",
		"preload=256.0 KB (overflow=1389)",
		"cacheBlocks=4.0 MB 16/24",
		"typeTreeBlocks=8",
		"asyncJobBlocks=11",
	} {
		if !strings.Contains(summary, want) {
			t.Fatalf("readPreviousPlayerLogSummary missing %q in %q", want, summary)
		}
	}

	// Missing Player.log returns empty summary
	if emptySum := readPreviousPlayerLogSummary(t.TempDir()); emptySum != "" {
		t.Fatalf("expected empty summary for missing Player.log, got %q", emptySum)
	}

	// Minimal Player.log without cache/typetree/async-job sections omits trailing block counters
	_ = os.Remove(oldLogPath)
	if err := os.WriteFile(newLogPath, []byte("[ALLOC_TEMP_MAIN]\nOverflow Count 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	minSummary := readPreviousPlayerLogSummary(pfx)
	if !strings.Contains(minSummary, "overflow=2") || strings.Contains(minSummary, "cacheBlocks=") {
		t.Fatalf("unexpected minimal summary: %q", minSummary)
	}
}

func TestManagerLaunchGuard(t *testing.T) {
	m := NewManager()
	if m.IsRunning() {
		t.Fatal("new manager should not report IsRunning=true")
	}
	if m.LogSeq() != 0 {
		t.Fatalf("expected initial LogSeq=0, got %d", m.LogSeq())
	}
	for i := 0; i < 405; i++ {
		m.appendLog("line")
	}
	if m.LogSeq() != 405 {
		t.Fatalf("expected LogSeq=405, got %d", m.LogSeq())
	}
	if gotLen := len(m.State().Logs); gotLen != 400 {
		t.Fatalf("expected capped log length 400, got %d", gotLen)
	}
	m.mu.Lock()
	m.state.Running = true
	m.mu.Unlock()
	if !m.IsRunning() {
		t.Fatal("manager should report IsRunning=true when state.Running is true")
	}
	m.mu.Lock()
	m.state.Running = false
	m.launching = true
	m.mu.Unlock()

	err := m.Launch(config.DefaultSettings(), t.TempDir(), "Arknights.exe", nil)
	if err == nil || !strings.Contains(err.Error(), "already in progress") {
		t.Fatalf("expected in-progress launch rejection, got %v", err)
	}

	m.mu.Lock()
	m.launching = false
	m.mu.Unlock()

	// Missing exe must fail cleanly and clear m.launching so subsequent launches aren't wedged
	err = m.Launch(config.DefaultSettings(), t.TempDir(), "Missing.exe", nil)
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected missing exe error, got %v", err)
	}
	m.mu.Lock()
	stillLaunching := m.launching
	m.mu.Unlock()
	if stillLaunching {
		t.Fatal("m.launching must be cleared after early Launch failure")
	}
}
