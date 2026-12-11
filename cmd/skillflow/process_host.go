package main

import (
	"context"

	daemonruntime "github.com/shinerio/skillflow/core/platform/daemon"
	"github.com/shinerio/skillflow/core/platform/logging"
)

// daemonHost owns the headless backend runtime: the App transport adapters,
// the daemon runtime, the HTTP gateway, and the background timers. It is the
// single implementation shared by the macOS helper process and the headless
// server build, so neither needs to keep its own copy of the wiring.
type daemonHost struct {
	app       *App
	runtime   *daemonruntime.Runtime
	service   *daemonruntime.Service
	statePath string
}

var startDaemonServiceWithOptionsFn = daemonruntime.StartServiceWithOptions

// startDaemonHost builds the backend runtime and starts the gateway.
//
// serviceOptions selects the gateway flavour: nil keeps the legacy loopback
// gateway used by the desktop helper (StartService), while a non-nil value
// starts the gateway with explicit listener, token, CORS, and static-file
// options for the headless server.
func startDaemonHost(dataDir, statePath string, serviceOptions *daemonruntime.ServiceOptions) (*daemonHost, error) {
	app := newDaemonAppFn()

	var syncLaunchAtLogin func(bool) error
	if serviceOptions == nil {
		syncLaunchAtLogin = app.syncLaunchAtLogin
	}

	rt, err := newDaemonRuntimeFn(dataDir, daemonruntime.Dependencies{
		RunUpgrade:          runStartupUpgrade,
		LoadConfig:          loadStartupConfig,
		NewLogger:           logging.New,
		SyncLaunchAtLogin:   syncLaunchAtLogin,
		RegisterAdapters:    registerAdapters,
		RegisterProviders:   registerProviders,
		BuiltinStarredRepos: builtinStarredRepoURLs,
	})
	if err != nil {
		return nil, err
	}
	app.applyRuntime(rt)

	handlers := daemonServiceHandlers(app)
	var service *daemonruntime.Service
	if serviceOptions == nil {
		service, err = startDaemonServiceFn(statePath, handlers)
	} else {
		service, err = startDaemonServiceWithOptionsFn(*serviceOptions, handlers)
	}
	if err != nil {
		return nil, err
	}
	service.SetEventHub(app.hub)

	startAppAutoSyncTimerFn(app, rt.ConfigSnapshot.Cloud.SyncIntervalMinutes)
	startAppSkillUpdateTimerFn(app)
	startAppBackgroundTasksFn(app)
	return &daemonHost{
		app:       app,
		runtime:   rt,
		service:   service,
		statePath: statePath,
	}, nil
}

// logf writes through the runtime logger when it is available.
func (h *daemonHost) logf(level logging.Level, format string, args ...any) {
	if h == nil || h.runtime == nil || h.runtime.Logger == nil {
		return
	}
	h.runtime.Logger.Logf(level, format, args...)
}

// closeService stops the gateway immediately. It mirrors the helper's
// closeDaemonService behaviour and is safe to call more than once.
func (h *daemonHost) closeService() {
	if h == nil || h.service == nil {
		return
	}
	if err := h.service.Close(); err != nil {
		h.logf(logging.LevelError, "daemon service stop failed: %v", err)
	}
	h.service = nil
}

// shutdown gracefully stops the gateway and the runtime timers.
func (h *daemonHost) shutdown(ctx context.Context) {
	if h == nil {
		return
	}
	if h.service != nil {
		if err := h.service.Shutdown(ctx); err != nil {
			h.logf(logging.LevelError, "daemon service shutdown failed: %v", err)
		}
		h.service = nil
	}
	if h.runtime != nil {
		h.runtime.StopAutoSyncTimer()
		h.runtime.StopSkillUpdateTimer()
	}
}
