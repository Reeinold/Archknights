package runner

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Arknights' in-game News is a separate CefViewWing/Unity "Form" window that Wine
// maps as its own top-level window. On a tiling compositor it can open behind a
// fullscreen game window or lose focus to Arknights via focus_on_activate. This
// watcher makes it behave like a real popup: floating, centered, borderless,
// focused, and raised above the game window — temporarily yielding only
// Hyprland's internal fullscreen state (keeping client fullscreen intact so
// Unity/DXVK never recreate their swapchain) and restoring it as soon as News
// closes.
//
// It talks to Hyprland through its own IPC only (hyprctl + socket2) and only
// runs while the game is running, so it never touches user config files and
// never raises a config-error banner.

const (
	// Use _v5 global guard so updated rules immediately apply without stale _v4 entries.
	// Explicitly set fullscreen = false to override user games-true-fullscreen rules that
	// match steam_proton windows. Never force tile/fullscreen/immediate on Arknights so
	// user's floating/windowed mode and smooth pacing are preserved.
	newsRuleSnippet = `if not _G.__arknights_news_rule_v5 then ` +
		`_G.__arknights_news_rule_v5 = hl.window_rule({ name = 'arknights-news-popup-v5', ` +
		`match = { class = '^(steam_proton|[Aa]rknights\\.exe)$', title = '^(Form)$' }, ` +
		`float = true, fullscreen = false, center = true, suppress_event = 'fullscreen maximize', ` +
		`no_anim = true, no_blur = true, no_shadow = true, no_dim = true, decorate = false }) ` +
		`end`

	// Keep the main Arknights window opaque, blur-free, and actively rendered even
	// when unfocused/occluded so Unity & DXVK swapchains never stall during News popups
	// or workspace switches. sync_fullscreen = false allows internal fullscreen state
	// to yield while keeping client fullscreen (2) untouched.
	gameRuleSnippet = `if not _G.__arknights_game_rule_v4 then ` +
		`_G.__arknights_game_rule_v4 = hl.window_rule({ name = 'arknights-game-window-v4', ` +
		`match = { class = '^(steam_proton|[Aa]rknights\\.exe)$', title = '^(Arknights)$' }, ` +
		`no_blur = true, no_shadow = true, no_anim = true, opaque = true, ` +
		`sync_fullscreen = false, render_unfocused = true }) ` +
		`end`

	defaultMonitorW = 1920
	defaultMonitorH = 1200

	newsSettleWindow   = 3 * time.Second
	newsRaiseCooldown  = 250 * time.Millisecond
	newsUrgentCooldown = 100 * time.Millisecond
	newsMaxSettleCount = 8
)

type hyprClient struct {
	Address               string `json:"address"`
	Mapped                bool   `json:"mapped"`
	Hidden                bool   `json:"hidden"`
	Visible               *bool  `json:"visible"`
	Floating              bool   `json:"floating"`
	Class                 string `json:"class"`
	Title                 string `json:"title"`
	Size                  [2]int `json:"size"`
	At                    [2]int `json:"at"`
	Monitor               int    `json:"monitor"`
	Fullscreen            int    `json:"fullscreen"`
	FullscreenClient      int    `json:"fullscreenClient"`
	AllowedOverFullscreen bool   `json:"allowedOverFullscreen"`
	FocusHistoryID        int    `json:"focusHistoryID"`
	Workspace             struct {
		ID int `json:"id"`
	} `json:"workspace"`
}

type hyprMonitor struct {
	ID      int     `json:"id"`
	X       int     `json:"x"`
	Y       int     `json:"y"`
	Width   int     `json:"width"`
	Height  int     `json:"height"`
	Scale   float64 `json:"scale"`
	Focused bool    `json:"focused"`
}

type newsActionKind int

const (
	actionYieldGameFS newsActionKind = iota + 1
	actionRaiseNews
	actionRestoreGameFS
	actionRefocusGame
)

type newsOverlayAction struct {
	Kind          newsActionKind
	Addr          string
	LowerGameAddr string
	StripFormFS   bool
	ResizeW       int
	ResizeH       int
	ForceMove     bool
	MoveX         int
	MoveY         int
	RestoreFS     int
	FirstPass     bool
}

// newsPass tracks how many times a News window has been raised and when.
type newsPass struct {
	n       int
	firstAt time.Time
	at      time.Time
}

type newsOverlayState struct {
	handled         map[string]*newsPass
	yieldedGameAddr string
	yieldedGameFS   int
	hadOpenForm     bool
	lastGameAddr    string
}

func newNewsOverlayState() *newsOverlayState {
	return &newsOverlayState{
		handled: map[string]*newsPass{},
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func targetNewsPopupSize(monW, monH int) (int, int) {
	if monW <= 0 {
		monW = defaultMonitorW
	}
	if monH <= 0 {
		monH = defaultMonitorH
	}
	return clampInt(monW*56/100, 860, 1200), clampInt(monH*48/100, 480, 700)
}

func targetNewsCenter(monW, monH, w, h int) (int, int) {
	return clampInt((monW-w)/2, 0, monW), clampInt((monH-h)/2, 0, monH)
}

func isFormOffCenter(form hyprClient, centerX, centerY int) bool {
	if form.Size[0] <= 0 || form.Size[1] <= 0 {
		return false
	}
	dx := form.At[0] - centerX
	if dx < 0 {
		dx = -dx
	}
	dy := form.At[1] - centerY
	if dy < 0 {
		dy = -dy
	}
	return dx > 40 || dy > 40
}

func (c hyprClient) isVisible() bool {
	if c.Visible != nil {
		return *c.Visible
	}
	return c.Mapped && !c.Hidden
}

func isGameClass(class string) bool {
	c := strings.ToLower(class)
	return c == "steam_proton" || c == "arknights.exe"
}

func isRelevantHyprEvent(line string) bool {
	if strings.HasPrefix(line, "closewindow>>") || strings.HasPrefix(line, "fullscreen>>") {
		return true
	}
	if strings.HasPrefix(line, "openwindow>>") || strings.HasPrefix(line, "windowtitle") || strings.HasPrefix(line, "activewindow>>") {
		lower := strings.ToLower(line)
		return strings.Contains(lower, "steam_proton") || strings.Contains(lower, "arknights") || strings.Contains(line, ",Form")
	}
	return false
}

// planNewsOverlayActions computes the Hyprland actions needed to keep any open
// Arknights News ("Form") window floating cleanly above the game without stealing
// focus from unrelated apps or dropping client fullscreen unnecessarily.
func planNewsOverlayActions(clients []hyprClient, state *newsOverlayState, monW, monH int, now time.Time) []newsOverlayAction {
	if state == nil {
		return nil
	}
	if state.handled == nil {
		state.handled = map[string]*newsPass{}
	}
	if monW <= 0 {
		monW = defaultMonitorW
	}
	if monH <= 0 {
		monH = defaultMonitorH
	}

	alive := make(map[string]bool, len(clients))
	clientByAddr := make(map[string]hyprClient, len(clients))
	aliveForm := make(map[string]bool)
	var forms []hyprClient
	gameByWS := map[int]hyprClient{}
	var anyGame *hyprClient

	for i := range clients {
		c := clients[i]
		alive[c.Address] = true
		clientByAddr[c.Address] = c
		if !c.Mapped || c.Hidden || !isGameClass(c.Class) {
			continue
		}
		if c.Title == "Form" {
			aliveForm[c.Address] = true
			forms = append(forms, c)
		} else if c.Title == "Arknights" {
			gameByWS[c.Workspace.ID] = c
			if anyGame == nil {
				gc := c
				anyGame = &gc
			}
		}
	}

	for addr := range state.handled {
		if !aliveForm[addr] {
			delete(state.handled, addr)
		}
	}

	var actions []newsOverlayAction
	yieldedThisPass := false

	// If no News window is mapped anymore, restore fullscreen on Arknights if we
	// yielded it, or return focus/top-order to Arknights so direct scanout resumes.
	if len(forms) == 0 {
		if state.yieldedGameAddr != "" {
			if alive[state.yieldedGameAddr] {
				fs := state.yieldedGameFS
				if fs == 0 {
					fs = 2
				}
				actions = append(actions, newsOverlayAction{
					Kind:      actionRestoreGameFS,
					Addr:      state.yieldedGameAddr,
					RestoreFS: fs,
				})
			}
			state.yieldedGameAddr = ""
			state.yieldedGameFS = 0
			state.hadOpenForm = false
		} else if state.hadOpenForm {
			state.hadOpenForm = false
			if lastArk, ok := clientByAddr[state.lastGameAddr]; ok && lastArk.FocusHistoryID != 0 {
				actions = append(actions, newsOverlayAction{
					Kind: actionRefocusGame,
					Addr: state.lastGameAddr,
				})
			}
		}
		return actions
	}

	popupW, popupH := targetNewsPopupSize(monW, monH)

	for _, form := range forms {
		st, seen := state.handled[form.Address]
		ark, hasArk := gameByWS[form.Workspace.ID]
		if !hasArk && anyGame != nil && anyGame.Workspace.ID == form.Workspace.ID {
			ark = *anyGame
			hasArk = true
		}

		if hasArk {
			state.hadOpenForm = true
			state.lastGameAddr = ark.Address
		}

		w, h := form.Size[0], form.Size[1]
		resizeW, resizeH := 0, 0
		oversized := w > monW*80/100 || h > monH*80/100
		tiny := (w > 0 && w < 320) || (h > 0 && h < 200)
		if oversized || tiny {
			resizeW, resizeH = popupW, popupH
		}
		effW, effH := w, h
		if resizeW > 0 && resizeH > 0 {
			effW, effH = resizeW, resizeH
		} else if effW <= 0 || effH <= 0 {
			effW, effH = popupW, popupH
		}
		centerX, centerY := targetNewsCenter(monW, monH, effW, effH)
		offCenter := isFormOffCenter(form, centerX, centerY)
		stuckTopLeft := offCenter && form.At[0] <= 48 && form.At[1] <= 64

		hiddenBehindFS := hasArk && ark.Fullscreen != 0 && (!form.AllowedOverFullscreen || !form.isVisible())
		gameStoleFocus := hasArk && ark.FocusHistoryID == 0 && form.FocusHistoryID > 0
		formTiledOrFS := !form.Floating || form.Fullscreen != 0
		gameOrFormFocused := !hasArk || ark.FocusHistoryID == 0 || form.FocusHistoryID == 0
		inSettleWindow := seen && now.Sub(st.firstAt) <= newsSettleWindow && st.n < newsMaxSettleCount+1

		shouldAct := false
		if !seen {
			shouldAct = true
		} else if (!form.isVisible() || hiddenBehindFS) && now.Sub(st.at) >= newsUrgentCooldown {
			shouldAct = true
		} else if formTiledOrFS && gameOrFormFocused && now.Sub(st.at) >= newsUrgentCooldown {
			shouldAct = true
		} else if (stuckTopLeft || (offCenter && inSettleWindow)) && gameOrFormFocused && now.Sub(st.at) >= newsUrgentCooldown {
			shouldAct = true
		} else if gameStoleFocus && inSettleWindow && now.Sub(st.at) >= newsUrgentCooldown {
			shouldAct = true
		} else if inSettleWindow && form.FocusHistoryID > 0 && now.Sub(st.at) >= newsRaiseCooldown {
			// Avoid stealing focus if an unrelated app owns focus while Form is visible.
			if !hasArk || ark.FocusHistoryID == 0 {
				shouldAct = true
			}
		}

		if !shouldAct {
			continue
		}

		firstPass := !seen
		if firstPass {
			st = &newsPass{firstAt: now}
			state.handled[form.Address] = st
		}
		st.n++
		st.at = now

		needYield := hasArk && ark.Fullscreen != 0 &&
			(!form.AllowedOverFullscreen || !form.isVisible() || (form.FocusHistoryID > 0 && ark.FocusHistoryID == 0))
		if needYield && !yieldedThisPass {
			actions = append(actions, newsOverlayAction{
				Kind: actionYieldGameFS,
				Addr: ark.Address,
			})
			state.yieldedGameAddr = ark.Address
			state.yieldedGameFS = ark.Fullscreen
			yieldedThisPass = true
		}

		lowerGameAddr := ""
		if hasArk && ark.Floating && ark.Fullscreen == 0 {
			lowerGameAddr = ark.Address
		}

		actions = append(actions, newsOverlayAction{
			Kind:          actionRaiseNews,
			Addr:          form.Address,
			LowerGameAddr: lowerGameAddr,
			StripFormFS:   form.Fullscreen != 0,
			ResizeW:       resizeW,
			ResizeH:       resizeH,
			ForceMove:     true,
			MoveX:         centerX,
			MoveY:         centerY,
			FirstPass:     firstPass,
		})
	}

	return actions
}

func hyprlandAvailable() (string, bool) {
	if os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") == "" {
		return "", false
	}
	p, err := exec.LookPath("hyprctl")
	if err != nil {
		return "", false
	}
	return p, true
}

func hyprctlRun(ctx context.Context, bin string, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, bin, args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func hasHyprError(out string) bool {
	lower := strings.ToLower(out)
	return strings.Contains(lower, "error") || strings.Contains(lower, "invalid") || strings.Contains(lower, "unknown")
}

// detectHyprlandLua returns true on Hyprland 0.57+ where the Lua IPC (`hyprctl eval`) is supported.
func detectHyprlandLua(ctx context.Context, bin string) bool {
	out, err := hyprctlRun(ctx, bin, "eval", "return 1")
	return err == nil && !hasHyprError(out)
}

// classicHyprRulesBatch returns semicolon-joined windowrulev2 commands for Hyprland <0.57.
func classicHyprRulesBatch() string {
	clsMatch := "class:^(steam_proton|[Aa]rknights\\.exe)$"
	formMatch := clsMatch + ",title:^(Form)$"
	gameMatch := clsMatch + ",title:^(Arknights)$"
	return strings.Join([]string{
		"keyword windowrulev2 float," + formMatch,
		"keyword windowrulev2 center," + formMatch,
		"keyword windowrulev2 suppressevent fullscreen maximize," + formMatch,
		"keyword windowrulev2 noblur," + formMatch,
		"keyword windowrulev2 noshadow," + formMatch,
		"keyword windowrulev2 noanim," + formMatch,
		"keyword windowrulev2 noborder," + formMatch,
		"keyword windowrulev2 opaque," + gameMatch,
		"keyword windowrulev2 noblur," + gameMatch,
		"keyword windowrulev2 noshadow," + gameMatch,
		"keyword windowrulev2 noanim," + gameMatch,
		"keyword windowrulev2 renderunfocused," + gameMatch,
		"keyword windowrulev2 syncfullscreen 0," + gameMatch,
	}, " ; ")
}

func queryPrimaryMonitorRect(ctx context.Context, bin string) (int, int, int, int) {
	out, err := hyprctlRun(ctx, bin, "-j", "monitors")
	if err != nil {
		return 0, 0, defaultMonitorW, defaultMonitorH
	}
	var mons []hyprMonitor
	if json.Unmarshal([]byte(out), &mons) != nil || len(mons) == 0 {
		return 0, 0, defaultMonitorW, defaultMonitorH
	}
	chosen := mons[0]
	for _, m := range mons {
		if m.Focused {
			chosen = m
			break
		}
	}
	w, h := chosen.Width, chosen.Height
	if chosen.Scale > 0 && chosen.Scale != 1 {
		w = int(float64(w) / chosen.Scale)
		h = int(float64(h) / chosen.Scale)
	}
	if w <= 0 || h <= 0 {
		return 0, 0, defaultMonitorW, defaultMonitorH
	}
	return chosen.X, chosen.Y, w, h
}

func hyprlandSocket2() string {
	rt := os.Getenv("XDG_RUNTIME_DIR")
	sig := os.Getenv("HYPRLAND_INSTANCE_SIGNATURE")
	if rt == "" || sig == "" {
		return ""
	}
	return filepath.Join(rt, "hypr", sig, ".socket2.sock")
}

func yieldGameFullscreen(ctx context.Context, bin, addr string, useLua bool, logFn func(string)) {
	var batch string
	if useLua {
		sel := "'address:" + addr + "'"
		batch = "dispatch hl.dsp.window.fullscreen_state({ internal = 0, client = 2, action = 'set', window = " + sel + " })"
	} else {
		batch = "dispatch focuswindow address:" + addr + " ; dispatch fullscreenstate 0 2"
	}
	out, err := hyprctlRun(ctx, bin, "--batch", batch)
	if err != nil || hasHyprError(out) {
		logFn(fmt.Sprintf("Game fullscreen yield reported: %v %s", err, strings.ReplaceAll(out, "\n", " ")))
		return
	}
	logFn("Temporarily yielded Arknights internal fullscreen so News stays in front (client fullscreen preserved)")
}

func restoreGameFullscreen(ctx context.Context, bin, addr string, fsMode int, useLua bool, logFn func(string)) {
	if fsMode != 1 && fsMode != 2 {
		fsMode = 2
	}
	var batch string
	if useLua {
		sel := "'address:" + addr + "'"
		batch = strings.Join([]string{
			fmt.Sprintf("dispatch hl.dsp.window.fullscreen_state({ internal = %d, client = 2, action = 'set', window = %s })", fsMode, sel),
			"dispatch hl.dsp.focus({ window = " + sel + " })",
		}, " ; ")
	} else {
		batch = fmt.Sprintf("dispatch focuswindow address:%s ; dispatch fullscreenstate %d 2", addr, fsMode)
	}
	out, err := hyprctlRun(ctx, bin, "--batch", batch)
	if err != nil || hasHyprError(out) {
		logFn(fmt.Sprintf("Game fullscreen restore reported: %v %s", err, strings.ReplaceAll(out, "\n", " ")))
		return
	}
	logFn("News closed; restored Arknights fullscreen")
}

func refocusGameWindow(ctx context.Context, bin, addr string, useLua bool) {
	if useLua {
		sel := "'address:" + addr + "'"
		_, _ = hyprctlRun(ctx, bin, "dispatch", "hl.dsp.focus({ window = "+sel+" })")
		return
	}
	_, _ = hyprctlRun(ctx, bin, "dispatch", "focuswindow", "address:"+addr)
}

// buildRaiseNewsCommands returns the ordered Hyprland 0.57.2 Lua dispatch commands
// that float, un-fullscreen, size, center, focus, and raise a News ("Form") window.
// Note: hl.dsp.window.float uses parseToggleStr() which only recognizes
// "enable"/"on"/"disable"/"off"/"toggle" — passing "set" silently toggles!
func buildRaiseNewsCommands(act newsOverlayAction) []string {
	sel := "'address:" + act.Addr + "'"
	var cmds []string
	if act.LowerGameAddr != "" {
		arkSel := "'address:" + act.LowerGameAddr + "'"
		cmds = append(cmds, "dispatch hl.dsp.window.alter_zorder({ mode = 'bottom', window = "+arkSel+" })")
	}
	if act.StripFormFS {
		cmds = append(cmds, "dispatch hl.dsp.window.fullscreen_state({ internal = 0, client = 0, action = 'set', window = "+sel+" })")
	}
	cmds = append(cmds,
		"dispatch hl.dsp.window.float({ action = 'enable', window = "+sel+" })",
	)
	if act.ResizeW > 0 && act.ResizeH > 0 {
		cmds = append(cmds, fmt.Sprintf("dispatch hl.dsp.window.resize({ x = %d, y = %d, relative = false, window = %s })", act.ResizeW, act.ResizeH, sel))
	}
	cmds = append(cmds,
		"dispatch hl.dsp.window.center({ window = "+sel+" })",
	)
	if act.ForceMove {
		cmds = append(cmds, fmt.Sprintf("dispatch hl.dsp.window.move({ x = %d, y = %d, relative = false, window = %s })", act.MoveX, act.MoveY, sel))
	}
	cmds = append(cmds,
		"dispatch hl.dsp.focus({ window = "+sel+" })",
		"dispatch hl.dsp.window.alter_zorder({ mode = 'top', window = "+sel+" })",
		"dispatch hl.dsp.window.bring_to_top()",
	)
	return cmds
}

// buildRaiseNewsCommandsClassic returns ordered classic dispatcher commands for Hyprland <0.57.
func buildRaiseNewsCommandsClassic(act newsOverlayAction) []string {
	var cmds []string
	if act.LowerGameAddr != "" {
		cmds = append(cmds, "dispatch alterzorder bottom,address:"+act.LowerGameAddr)
	}
	if act.StripFormFS {
		cmds = append(cmds,
			"dispatch focuswindow address:"+act.Addr,
			"dispatch fullscreenstate 0 0",
		)
	}
	cmds = append(cmds, "dispatch setfloating address:"+act.Addr)
	if act.ResizeW > 0 && act.ResizeH > 0 {
		cmds = append(cmds, fmt.Sprintf("dispatch resizewindowpixel exact %d %d,address:%s", act.ResizeW, act.ResizeH, act.Addr))
	}
	cmds = append(cmds,
		"dispatch focuswindow address:"+act.Addr,
		"dispatch centerwindow",
	)
	if act.ForceMove {
		cmds = append(cmds, fmt.Sprintf("dispatch movewindowpixel exact %d %d,address:%s", act.MoveX, act.MoveY, act.Addr))
	}
	cmds = append(cmds,
		"dispatch alterzorder top,address:"+act.Addr,
		"dispatch bringactivetotop",
	)
	return cmds
}

func raiseNewsWindow(ctx context.Context, bin string, act newsOverlayAction, useLua bool, logFn func(string)) {
	var cmds []string
	if useLua {
		cmds = buildRaiseNewsCommands(act)
	} else {
		cmds = buildRaiseNewsCommandsClassic(act)
	}
	out, err := hyprctlRun(ctx, bin, "--batch", strings.Join(cmds, " ; "))
	if err != nil || hasHyprError(out) {
		if act.FirstPass {
			logFn(fmt.Sprintf("News popup raise reported: %v %s", err, strings.ReplaceAll(out, "\n", " ")))
		}
		return
	}
	if act.FirstPass {
		logFn("News window " + act.Addr + " floated, centered and raised in front of Arknights")
	}
}

// WatchHyprlandNews runs until ctx is cancelled. It is a no-op outside Hyprland.
func WatchHyprlandNews(ctx context.Context, logFn func(string)) {
	bin, ok := hyprlandAvailable()
	if !ok {
		return
	}
	useLua := detectHyprlandLua(ctx, bin)
	if useLua {
		if out, err := hyprctlRun(ctx, bin, "eval", newsRuleSnippet+" "+gameRuleSnippet); err != nil || hasHyprError(out) {
			logFn(fmt.Sprintf("Hyprland window rules not applied (watcher still active): %v %s", err, out))
		} else {
			logFn("Hyprland (Lua) Arknights + News popup rules ready")
		}
	} else {
		if out, err := hyprctlRun(ctx, bin, "--batch", classicHyprRulesBatch()); err != nil || hasHyprError(out) {
			logFn(fmt.Sprintf("Hyprland classic window rules not applied (watcher still active): %v %s", err, out))
		} else {
			logFn("Hyprland (classic) Arknights + News popup rules ready")
		}
	}

	monX, monY, monW, monH := queryPrimaryMonitorRect(ctx, bin)

	trigger := make(chan struct{}, 1)
	sockConnected := make(chan bool, 1)
	poke := func() {
		select {
		case trigger <- struct{}{}:
		default:
		}
	}

	// Event-driven wake-ups through Hyprland's socket2
	if sock := hyprlandSocket2(); sock != "" {
		go func() {
			var d net.Dialer
			conn, err := d.DialContext(ctx, "unix", sock)
			if err != nil {
				sockConnected <- false
				return
			}
			sockConnected <- true
			go func() { <-ctx.Done(); _ = conn.Close() }()
			sc := bufio.NewScanner(conn)
			for sc.Scan() {
				l := sc.Text()
				if isRelevantHyprEvent(l) {
					poke()
				}
			}
		}()
	} else {
		sockConnected <- false
	}

	pollInterval := 2 * time.Second
	select {
	case ok := <-sockConnected:
		if ok {
			pollInterval = 10 * time.Second
		}
	case <-time.After(300 * time.Millisecond):
	case <-ctx.Done():
		return
	}

	state := newNewsOverlayState()
	ticker := time.NewTicker(pollInterval) // low-overhead safety net when socket2 is active
	defer ticker.Stop()

	check := func() {
		out, err := hyprctlRun(ctx, bin, "-j", "clients")
		if err != nil {
			return
		}
		var clients []hyprClient
		if json.Unmarshal([]byte(out), &clients) != nil {
			return
		}
		for _, act := range planNewsOverlayActions(clients, state, monW, monH, time.Now()) {
			switch act.Kind {
			case actionYieldGameFS:
				yieldGameFullscreen(ctx, bin, act.Addr, useLua, logFn)
			case actionRaiseNews:
				if act.ForceMove {
					act.MoveX += monX
					act.MoveY += monY
				}
				raiseNewsWindow(ctx, bin, act, useLua, logFn)
			case actionRestoreGameFS:
				restoreGameFullscreen(ctx, bin, act.Addr, act.RestoreFS, useLua, logFn)
			case actionRefocusGame:
				refocusGameWindow(ctx, bin, act.Addr, useLua)
			}
		}
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-trigger:
			check()
			// re-assert twice to catch Wine/CefViewWing post-map focus bounces and delayed (0,0) moves
			for _, wait := range []time.Duration{180 * time.Millisecond, 450 * time.Millisecond} {
				select {
				case <-time.After(wait):
					check()
				case <-ctx.Done():
					return
				}
			}
		case <-ticker.C:
			check()
		}
	}
}
