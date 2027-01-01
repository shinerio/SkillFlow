package domain

// HookPreset describes a ready-to-import security or workflow hook bundle.
// Each preset ships both a POSIX shell script (.sh) and a PowerShell companion (.ps1)
// so synced bundles execute reliably across macOS, Linux, and Windows.
type HookPreset struct {
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	Description      string            `json:"description"`
	Category         string            `json:"category"`
	SecurityBlocking bool              `json:"securityBlocking"`
	Hook             Hook              `json:"hook"`
	Scripts          map[string]string `json:"scripts,omitempty"`
}

func BuiltinPresets() []HookPreset {
	return []HookPreset{
		{
			ID:               "preset-secret-guard",
			Name:             "Secret Guard",
			Description:      "Blocks tool writes that contain API keys, private keys, or access tokens (exit 2).",
			Category:         "Security",
			SecurityBlocking: true,
			Hook: Hook{
				ID:          "secret-guard",
				Name:        "Secret Guard",
				Description: "Prevents writing hardcoded secrets (AWS keys, GitHub PATs, private keys, OpenAI/Anthropic tokens) to files.",
				Category:    "Security",
				Enabled:     true,
				Event:       EventPreToolUse,
				Matcher: HookMatcher{
					Capabilities: []string{CapabilityFileWrite},
				},
				Handler: HookHandler{
					Type:       HandlerCommand,
					Command:    `sh "${HOOK_DIR}/scripts/secret-guard.sh"`,
					TimeoutSec: 10,
					FailClosed: true,
				},
				Tags: []string{"security", "secrets", "guardrail"},
			},
			Scripts: map[string]string{
				"secret-guard.sh": `#!/bin/sh
set -eu
PAYLOAD="$(cat)"
if printf '%s' "$PAYLOAD" | grep -Eq '(AKIA[0-9A-Z]{16}|ghp_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|sk-[A-Za-z0-9]{20,}|sk-ant-[A-Za-z0-9_-]{20,}|-----BEGIN (RSA |EC |OPENSSH )?PRIVATE KEY-----)'; then
  printf '{"permissionDecision":"deny","permissionDecisionReason":"Blocked by SkillFlow Secret Guard: potential secret detected in write payload."}\n'
  echo "Blocked by SkillFlow Secret Guard: potential secret detected." >&2
  exit 2
fi
exit 0
`,
				"secret-guard.ps1": `$payload = [Console]::In.ReadToEnd()
if ($payload -match '(AKIA[0-9A-Z]{16}|ghp_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|sk-[A-Za-z0-9]{20,}|sk-ant-[A-Za-z0-9_-]{20,}|-----BEGIN (RSA |EC |OPENSSH )?PRIVATE KEY-----)') {
  Write-Output '{"permissionDecision":"deny","permissionDecisionReason":"Blocked by SkillFlow Secret Guard: potential secret detected in write payload."}'
  [Console]::Error.WriteLine('Blocked by SkillFlow Secret Guard: potential secret detected.')
  exit 2
}
exit 0
`,
			},
		},
		{
			ID:               "preset-dangerous-shell-guard",
			Name:             "Dangerous Shell Guard",
			Description:      "Blocks destructive shell commands such as rm -rf /, force pushes to main, or curl|sh pipes (exit 2).",
			Category:         "Security",
			SecurityBlocking: true,
			Hook: Hook{
				ID:          "dangerous-shell-guard",
				Name:        "Dangerous Shell Guard",
				Description: "Intercepts high-risk shell commands before execution and exits with code 2.",
				Category:    "Security",
				Enabled:     true,
				Event:       EventPreToolUse,
				Matcher: HookMatcher{
					Capabilities: []string{CapabilityShell},
				},
				Handler: HookHandler{
					Type:       HandlerCommand,
					Command:    `sh "${HOOK_DIR}/scripts/dangerous-shell-guard.sh"`,
					TimeoutSec: 10,
					FailClosed: true,
				},
				Tags: []string{"security", "shell", "guardrail"},
			},
			Scripts: map[string]string{
				"dangerous-shell-guard.sh": `#!/bin/sh
set -eu
PAYLOAD="$(cat)"
if printf '%s' "$PAYLOAD" | grep -Eiq '(rm[[:space:]]+-rf[[:space:]]+/([[:space:]"'"'"']|$)|git[[:space:]]+push[[:space:]]+.*(--force|-f)[[:space:]]+.*(main|master)|curl[[:space:]].*\|[[:space:]]*(sh|bash)|wget[[:space:]].*\|[[:space:]]*(sh|bash)|mkfs\.|dd[[:space:]]+if=)'; then
  printf '{"permissionDecision":"deny","permissionDecisionReason":"Blocked by SkillFlow Dangerous Shell Guard: destructive command pattern matched."}\n'
  echo "Blocked by SkillFlow Dangerous Shell Guard: destructive command detected." >&2
  exit 2
fi
exit 0
`,
				"dangerous-shell-guard.ps1": `$payload = [Console]::In.ReadToEnd()
if ($payload -imatch '(rm\s+-rf\s+/(\s|["'']|$)|git\s+push\s+.*(--force|-f)\s+.*(main|master)|curl\s.*\|\s*(sh|bash)|wget\s.*\|\s*(sh|bash)|mkfs\.|dd\s+if=|Remove-Item\s+.*-Recurse.*-Force\s+[A-Z]:\\)') {
  Write-Output '{"permissionDecision":"deny","permissionDecisionReason":"Blocked by SkillFlow Dangerous Shell Guard: destructive command pattern matched."}'
  [Console]::Error.WriteLine('Blocked by SkillFlow Dangerous Shell Guard: destructive command detected.')
  exit 2
}
exit 0
`,
			},
		},
		{
			ID:               "preset-auto-format",
			Name:             "Auto-Format on Write",
			Description:      "Runs gofmt / prettier if available after file edits (non-blocking).",
			Category:         "Automation",
			SecurityBlocking: false,
			Hook: Hook{
				ID:          "auto-format",
				Name:        "Auto-Format on Write",
				Description: "Best-effort formatter triggered after file write tool invocations.",
				Category:    "Automation",
				Enabled:     true,
				Event:       EventPostToolUse,
				Matcher: HookMatcher{
					Capabilities: []string{CapabilityFileWrite},
				},
				Handler: HookHandler{
					Type:       HandlerCommand,
					Command:    `sh "${HOOK_DIR}/scripts/auto-format.sh"`,
					TimeoutSec: 15,
				},
				Tags: []string{"format", "automation"},
			},
			Scripts: map[string]string{
				"auto-format.sh": `#!/bin/sh
set -eu
PAYLOAD="$(cat)"
FILE_PATH="$(printf '%s' "$PAYLOAD" | sed -n 's/.*"file_path"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)"
if [ -z "$FILE_PATH" ] || [ ! -f "$FILE_PATH" ]; then
  exit 0
fi
case "$FILE_PATH" in
  *.go)
    command -v gofmt >/dev/null 2>&1 && gofmt -w "$FILE_PATH" || true
    ;;
  *.ts|*.tsx|*.js|*.jsx|*.json)
    command -v prettier >/dev/null 2>&1 && prettier --write "$FILE_PATH" >/dev/null 2>&1 || true
    ;;
esac
exit 0
`,
				"auto-format.ps1": `$payload = [Console]::In.ReadToEnd()
try {
  $json = $payload | ConvertFrom-Json
  $filePath = $json.tool_input.file_path
  if ($filePath -and (Test-Path -LiteralPath $filePath -PathType Leaf)) {
    if ($filePath.EndsWith('.go') -and (Get-Command gofmt -ErrorAction SilentlyContinue)) {
      & gofmt -w $filePath | Out-Null
    } elseif ($filePath -match '\.(ts|tsx|js|jsx|json)$' -and (Get-Command prettier -ErrorAction SilentlyContinue)) {
      & prettier --write $filePath 2>$null | Out-Null
    }
  }
} catch {}
exit 0
`,
			},
		},
		{
			ID:               "preset-session-notify",
			Name:             "Session Completion Log",
			Description:      "Logs a timestamped completion line when an agent session stops.",
			Category:         "Notification",
			SecurityBlocking: false,
			Hook: Hook{
				ID:          "session-notify",
				Name:        "Session Completion Log",
				Description: "Records a concise notification message on agent stop events.",
				Category:    "Notification",
				Enabled:     true,
				Event:       EventStop,
				Handler: HookHandler{
					Type:       HandlerCommand,
					Command:    `sh "${HOOK_DIR}/scripts/session-notify.sh"`,
					TimeoutSec: 5,
				},
				Tags: []string{"notify", "audit"},
			},
			Scripts: map[string]string{
				"session-notify.sh": `#!/bin/sh
set -eu
cat >/dev/null
printf '[SkillFlow Hook] Agent session completed at %s\n' "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
exit 0
`,
				"session-notify.ps1": `[void][Console]::In.ReadToEnd()
$ts = [DateTime]::UtcNow.ToString('yyyy-MM-ddTHH:mm:ssZ')
Write-Output "[SkillFlow Hook] Agent session completed at $ts"
exit 0
`,
			},
		},
	}
}

func FindPreset(presetID string) (HookPreset, bool) {
	for _, p := range BuiltinPresets() {
		if p.ID == presetID {
			return p, true
		}
	}
	return HookPreset{}, false
}
