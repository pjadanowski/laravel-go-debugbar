package debugbar

import (
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// loaded is when this package was initialized, the start of the process
// where /proc can't tell.
var loaded = time.Now()

// BootInfo describes the process's start, which happens once and not per
// request.
type BootInfo struct {
	StartedAt    string  `json:"started_at"`
	ReadyMS      float64 `json:"ready_ms"`
	UptimeS      float64 `json:"uptime_s"`
	FirstRequest bool    `json:"first_request"`
}

// processStart returns when the process started: from /proc on Linux, to
// about 10 ms, or else when this package was initialized.
var processStart = sync.OnceValue(func() time.Time {
	if started, ok := procStart(time.Now()); ok && !started.After(loaded) && loaded.Sub(started) < 24*time.Hour*365 {
		return started
	}

	return loaded
})

// procStart reads the process's start time, in clock ticks after boot,
// from /proc/self/stat, and the time since boot from /proc/uptime.
func procStart(now time.Time) (time.Time, bool) {
	stat, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		return time.Time{}, false
	}
	// The command name may hold spaces, so fields count from its ")".
	closing := strings.LastIndexByte(string(stat), ')')
	if closing < 0 {
		return time.Time{}, false
	}
	fields := strings.Fields(string(stat[closing+1:]))
	// starttime is field 22; fields here start at field 3.
	if len(fields) < 20 {
		return time.Time{}, false
	}
	ticks, err := strconv.ParseUint(fields[19], 10, 64)
	if err != nil {
		return time.Time{}, false
	}
	uptime, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return time.Time{}, false
	}
	first, _, _ := strings.Cut(strings.TrimSpace(string(uptime)), " ")
	seconds, err := strconv.ParseFloat(first, 64)
	if err != nil {
		return time.Time{}, false
	}
	// Linux reports starttime in USER_HZ, which is 100 on every
	// architecture Go supports.
	const userHZ = 100
	booted := now.Add(-time.Duration(seconds * float64(time.Second)))

	return booted.Add(time.Duration(ticks) * time.Second / userHZ), true
}

// bootInfo returns the boot for a request at now; first is whether it is
// the first recorded request of the application.
func (b *Debugbar) bootInfo(now time.Time, first bool) BootInfo {
	started := processStart()
	ready := b.readyAt()
	if ready.IsZero() || ready.Before(started) {
		ready = now
	}

	return BootInfo{
		StartedAt:    formatTime(started),
		ReadyMS:      ms(ready.Sub(started)),
		UptimeS:      float64(now.Sub(started).Milliseconds()) / 1000,
		FirstRequest: first,
	}
}

func (b *Debugbar) readyAt() time.Time {
	b.mu.RLock()
	defer b.mu.RUnlock()

	return b.ready
}

func (b *Debugbar) markReady(at time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.ready = at
}
