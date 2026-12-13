package main

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	memoryExternalWatchDuration    = 10 * time.Minute
	memoryExternalWatchInterval    = 1 * time.Second
	memoryExternalWatchMaxInterval = 3 * time.Second
)

type memoryFileStamp struct {
	modTime time.Time
	size    int64
}

var (
	externalMemoryWatchMu     sync.Mutex
	externalMemoryWatchCancel = map[string]context.CancelFunc{}
)

func watchMemoryFileChanges(ctx context.Context, path string, interval time.Duration, onChange func()) {
	if path == "" || onChange == nil {
		return
	}
	baseInterval := interval
	maxInterval := interval
	if baseInterval <= 0 {
		baseInterval = memoryExternalWatchInterval
		maxInterval = memoryExternalWatchMaxInterval
	}

	current, err := readMemoryFileStamp(path)
	if err != nil {
		return
	}

	go func() {
		wait := baseInterval
		timer := time.NewTimer(wait)
		deadline := time.NewTimer(memoryExternalWatchDuration)
		defer timer.Stop()
		defer deadline.Stop()

		idleTicks := 0
		for {
			select {
			case <-ctx.Done():
				return
			case <-deadline.C:
				return
			case <-timer.C:
				next, err := readMemoryFileStamp(path)
				if err == nil && next != current {
					current = next
					idleTicks = 0
					wait = baseInterval
					onChange()
				} else if maxInterval > wait {
					idleTicks++
					if idleTicks >= 5 {
						wait *= 2
						if wait > maxInterval {
							wait = maxInterval
						}
						idleTicks = 0
					}
				}
				timer.Reset(wait)
			}
		}
	}()
}

func readMemoryFileStamp(path string) (memoryFileStamp, error) {
	info, err := os.Stat(path)
	if err != nil {
		return memoryFileStamp{}, err
	}
	return memoryFileStamp{modTime: info.ModTime().UTC(), size: info.Size()}, nil
}

func (a *App) watchExternalMemoryChanges(memoryType, moduleName, path string) {
	if a == nil || path == "" {
		return
	}

	parentCtx := a.ctx
	if parentCtx == nil {
		parentCtx = context.Background()
	}

	cleanPath := filepath.Clean(path)
	watchCtx, cancel := context.WithCancel(parentCtx)

	externalMemoryWatchMu.Lock()
	if prevCancel, ok := externalMemoryWatchCancel[cleanPath]; ok {
		prevCancel()
	}
	externalMemoryWatchCancel[cleanPath] = cancel
	externalMemoryWatchMu.Unlock()

	watchMemoryFileChanges(watchCtx, cleanPath, 0, func() {
		payload := map[string]interface{}{"type": memoryType}
		if moduleName != "" {
			payload["name"] = moduleName
		}
		a.emitMemoryEvent(EventMemoryContentChanged, payload)
	})
}
