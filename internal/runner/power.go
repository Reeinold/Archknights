package runner

import (
	"context"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// BoostPowerProfile switches power-profiles-daemon to "performance" while the game runs
// (laptop APUs otherwise clock down between frames, which shows up as FPS going up and
// down in stages) and returns a function that restores the previous profile.
// It is a no-op when powerprofilesctl is missing or the profile is unavailable.
func BoostPowerProfile(logFn func(string)) func() {
	bin, err := exec.LookPath("powerprofilesctl")
	if err != nil {
		return func() {}
	}
	run := func(args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, bin, args...).Output()
		return strings.TrimSpace(string(out)), err
	}
	prev, err := run("get")
	if err != nil || prev == "" || prev == "performance" {
		return func() {}
	}
	if _, err := run("set", "performance"); err != nil {
		return func() {}
	}
	logFn("Power profile: " + prev + " -> performance (restored when the game exits)")
	var once sync.Once
	return func() {
		once.Do(func() {
			if _, err := run("set", prev); err == nil {
				logFn("Power profile restored to " + prev)
			}
		})
	}
}
