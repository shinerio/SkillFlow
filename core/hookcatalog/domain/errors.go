package domain

import "errors"

var (
	ErrHookNotFound        = errors.New("hook not found")
	ErrHookExists          = errors.New("hook already exists")
	ErrInvalidHook         = errors.New("invalid hook definition")
	ErrVaultLocked         = errors.New("master password vault is locked")
	ErrVaultNotInitialized = errors.New("master password vault is not initialized")
	ErrScriptNotFound      = errors.New("hook script not found")
	ErrInvalidScriptName   = errors.New("invalid hook script name")
	ErrRateLimited         = errors.New("dry-run rate limit exceeded; please wait briefly before retrying")
	ErrUnsupportedAgent    = errors.New("agent does not support declarative hooks")
)
