package service

import (
	"os"
	"os/exec"
	"strconv"
	"sync"
)

// awake keeps the Mac from idle-sleeping while any job runs (raw requirement FR-10.3). Jobs of the
// render and Claude queues can overlap, so holds are counted; the first starts the assertion and
// the last ends it.
type awake struct {
	mu    sync.Mutex
	n     int
	start func() (stop func())
	stop  func()
}

func newAwake(start func() (stop func())) *awake { return &awake{start: start} }

// hold starts keeping the Mac awake (if not already) and returns the release for this hold.
func (a *awake) hold() (release func()) {
	a.mu.Lock()
	a.n++
	if a.n == 1 && a.start != nil {
		a.stop = a.start()
	}
	a.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			a.mu.Lock()
			defer a.mu.Unlock()
			a.n--
			if a.n == 0 && a.stop != nil {
				a.stop()
				a.stop = nil
			}
		})
	}
}

// caffeinate runs `caffeinate -i -w <app pid>`: no idle sleep until stopped, and it exits by
// itself if the app dies first. Without caffeinate nothing happens.
func caffeinate() (stop func()) {
	cmd := exec.Command("/usr/bin/caffeinate", "-i", "-w", strconv.Itoa(os.Getpid()))
	if err := cmd.Start(); err != nil {
		return func() {}
	}
	return func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}
}
