package repository

import "github.com/shinerio/skillflow/core/hookcatalog/domain"

const MaxScriptSizeBytes = 512 * 1024 // 512 KiB

type HookRepository interface {
	ListHooks() ([]*domain.Hook, error)
	GetHook(id string) (*domain.Hook, error)
	SaveHook(hook *domain.Hook) error
	DeleteHook(id string) error
	// DeleteHookKeepScripts removes hook.json, secrets.sfenc, and the catalog index
	// entry while leaving scripts/ intact for detached native installations.
	DeleteHookKeepScripts(id string) error
	HookDir(id string) string

	ListScripts(hookID string) ([]string, error)
	ReadScript(hookID, scriptName string) (string, error)
	WriteScript(hookID, scriptName, content string) error
	DeleteScript(hookID, scriptName string) error

	HasSecrets(hookID string) bool
	SecretsFingerprint(hookID string) string
	ReadSecrets(hookID string) (*domain.HookSecretPayload, error)
	WriteSecrets(hookID string, payload *domain.HookSecretPayload) error
	DeleteSecrets(hookID string) error

	LoadLocalState() (*domain.LocalHooksState, error)
	SaveLocalState(state *domain.LocalHooksState) error
	UpdateLocalState(fn func(state *domain.LocalHooksState) error) error
}
