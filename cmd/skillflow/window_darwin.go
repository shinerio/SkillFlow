//go:build darwin

package main

import (
	"context"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

var (
	darwinApplyRegularPolicyFn      = applyDarwinRegularPolicy
	darwinRuntimeShowFn             = runtime.Show
	darwinRuntimeWindowShowFn       = runtime.WindowShow
	darwinRuntimeWindowUnminimiseFn = runtime.WindowUnminimise
)

func showMainWindowNative(ctx context.Context) error {
	darwinApplyRegularPolicyFn()
	darwinRuntimeShowFn(ctx)
	darwinRuntimeWindowShowFn(ctx)
	darwinRuntimeWindowUnminimiseFn(ctx)
	return nil
}

func applyNativeAppIcon() {
	applyDarwinAppIcon()
}
