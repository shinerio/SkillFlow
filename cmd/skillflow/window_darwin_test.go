//go:build darwin

package main

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShowMainWindowNativeForUIProcess(t *testing.T) {
	restore := stubDarwinWindowRuntime()
	t.Cleanup(restore)

	calls := make([]string, 0, 4)
	darwinApplyRegularPolicyFn = func() {
		calls = append(calls, "apply_regular_policy")
	}
	darwinRuntimeShowFn = func(context.Context) {
		calls = append(calls, "show")
	}
	darwinRuntimeWindowShowFn = func(context.Context) {
		calls = append(calls, "window_show")
	}
	darwinRuntimeWindowUnminimiseFn = func(context.Context) {
		calls = append(calls, "window_unminimise")
	}

	require.NoError(t, showMainWindowNative(context.Background()))
	assert.Equal(t, []string{
		"apply_regular_policy",
		"show",
		"window_show",
		"window_unminimise",
	}, calls)
}

func stubDarwinWindowRuntime() func() {
	prevApplyRegularPolicyFn := darwinApplyRegularPolicyFn
	prevRuntimeShowFn := darwinRuntimeShowFn
	prevRuntimeWindowShowFn := darwinRuntimeWindowShowFn
	prevRuntimeWindowUnminimiseFn := darwinRuntimeWindowUnminimiseFn

	return func() {
		darwinApplyRegularPolicyFn = prevApplyRegularPolicyFn
		darwinRuntimeShowFn = prevRuntimeShowFn
		darwinRuntimeWindowShowFn = prevRuntimeWindowShowFn
		darwinRuntimeWindowUnminimiseFn = prevRuntimeWindowUnminimiseFn
	}
}
