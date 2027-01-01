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
is_antigravity_payload() {
  if command -v jq >/dev/null 2>&1; then
    printf '%s' "$1" | jq -e 'type == "object" and has("conversationId") and (has("session_id") | not) and (has("transcript_path") | not)' >/dev/null 2>&1
    return $?
  elif command -v node >/dev/null 2>&1; then
    printf '%s' "$1" | node -e 'const fs=require("fs");try{const o=JSON.parse(fs.readFileSync(0,"utf8"));process.exit(o&&typeof o==="object"&&!Array.isArray(o)&&Object.prototype.hasOwnProperty.call(o,"conversationId")&&!Object.prototype.hasOwnProperty.call(o,"session_id")&&!Object.prototype.hasOwnProperty.call(o,"transcript_path")?0:1)}catch{process.exit(1)}'
    return $?
  elif command -v python3 >/dev/null 2>&1; then
    printf '%s' "$1" | python3 -c 'import json,sys; o=json.load(sys.stdin); sys.exit(0 if isinstance(o,dict) and "conversationId" in o and "session_id" not in o and "transcript_path" not in o else 1)' 2>/dev/null
    return $?
  fi
  printf '%s' "$1" | grep -Eq '(\{|,)[[:space:]]*"conversationId"[[:space:]]*:[[:space:]]*"' \
    && printf '%s' "$1" | grep -Eq '(\{|,)[[:space:]]*"hookEventName"[[:space:]]*:[[:space:]]*"(PreToolUse|PostToolUse|Stop|SessionStart|PreInvocation|PostInvocation)"'
}
if printf '%s' "$PAYLOAD" | grep -Eq '(AKIA[0-9A-Z]{16}|ghp_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|sk-[A-Za-z0-9]{20,}|sk-ant-[A-Za-z0-9_-]{20,}|-----BEGIN (RSA |EC |OPENSSH )?PRIVATE KEY-----)'; then
  if is_antigravity_payload "$PAYLOAD"; then
    printf '{"decision":"deny","reason":"Blocked by SkillFlow Secret Guard: potential secret detected in write payload."}\n'
    exit 0
  fi
  printf '{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"Blocked by SkillFlow Secret Guard: potential secret detected in write payload."}}\n'
  echo "Blocked by SkillFlow Secret Guard: potential secret detected." >&2
  exit 2
fi
exit 0
`,
				"secret-guard.ps1": `$payload = [Console]::In.ReadToEnd()
if ($payload -match '(AKIA[0-9A-Z]{16}|ghp_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|sk-[A-Za-z0-9]{20,}|sk-ant-[A-Za-z0-9_-]{20,}|-----BEGIN (RSA |EC |OPENSSH )?PRIVATE KEY-----)') {
  $isAntigravity = $false
  try {
    if ($payload.Trim()) {
      $j = $payload | ConvertFrom-Json
      $props = $j.PSObject.Properties.Name
      if (($props -contains 'conversationId') -and -not ($props -contains 'session_id') -and -not ($props -contains 'transcript_path')) {
        $isAntigravity = $true
      }
    }
  } catch {}
  if ($isAntigravity) {
    Write-Output '{"decision":"deny","reason":"Blocked by SkillFlow Secret Guard: potential secret detected in write payload."}'
    exit 0
  }
  Write-Output '{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"Blocked by SkillFlow Secret Guard: potential secret detected in write payload."}}'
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
is_antigravity_payload() {
  if command -v jq >/dev/null 2>&1; then
    printf '%s' "$1" | jq -e 'type == "object" and has("conversationId") and (has("session_id") | not) and (has("transcript_path") | not)' >/dev/null 2>&1
    return $?
  elif command -v node >/dev/null 2>&1; then
    printf '%s' "$1" | node -e 'const fs=require("fs");try{const o=JSON.parse(fs.readFileSync(0,"utf8"));process.exit(o&&typeof o==="object"&&!Array.isArray(o)&&Object.prototype.hasOwnProperty.call(o,"conversationId")&&!Object.prototype.hasOwnProperty.call(o,"session_id")&&!Object.prototype.hasOwnProperty.call(o,"transcript_path")?0:1)}catch{process.exit(1)}'
    return $?
  elif command -v python3 >/dev/null 2>&1; then
    printf '%s' "$1" | python3 -c 'import json,sys; o=json.load(sys.stdin); sys.exit(0 if isinstance(o,dict) and "conversationId" in o and "session_id" not in o and "transcript_path" not in o else 1)' 2>/dev/null
    return $?
  fi
  printf '%s' "$1" | grep -Eq '(\{|,)[[:space:]]*"conversationId"[[:space:]]*:[[:space:]]*"' \
    && printf '%s' "$1" | grep -Eq '(\{|,)[[:space:]]*"hookEventName"[[:space:]]*:[[:space:]]*"(PreToolUse|PostToolUse|Stop|SessionStart|PreInvocation|PostInvocation)"'
}
extract_command_text() {
  if command -v jq >/dev/null 2>&1; then
    printf '%s' "$1" | jq -r '(.tool_input.command // .toolCall.args.CommandLine // .toolCall.args.command // .command // empty)' 2>/dev/null || true
    return
  elif command -v node >/dev/null 2>&1; then
    printf '%s' "$1" | node -e 'const fs=require("fs");try{const o=JSON.parse(fs.readFileSync(0,"utf8"));const c=o?.tool_input?.command??o?.toolCall?.args?.CommandLine??o?.toolCall?.args?.command??o?.command??"";if(typeof c==="string")process.stdout.write(c);}catch{}' 2>/dev/null || true
    return
  elif command -v python3 >/dev/null 2>&1; then
    printf '%s' "$1" | python3 -c 'import json,sys
try:
 o=json.load(sys.stdin)
 c=(o.get("tool_input") or {}).get("command") or ((o.get("toolCall") or {}).get("args") or {}).get("CommandLine") or ((o.get("toolCall") or {}).get("args") or {}).get("command") or o.get("command") or ""
 if isinstance(c,str): sys.stdout.write(c)
except Exception: pass' 2>/dev/null || true
    return
  fi
}
CMD_TEXT="$(extract_command_text "$PAYLOAD")"
CHECK_TARGET="$PAYLOAD"
if [ -n "$CMD_TEXT" ]; then
  CHECK_TARGET="$CMD_TEXT"
fi
if printf '%s' "$CHECK_TARGET" | grep -Eiq '(rm[[:space:]]+-rf[[:space:]]+/([[:space:]"'"'"']|$)|git[[:space:]]+push[[:space:]]+.*(--force|-f)[[:space:]]+.*(main|master)|curl[[:space:]].*\|[[:space:]]*(sh|bash)|wget[[:space:]].*\|[[:space:]]*(sh|bash)|mkfs\.|dd[[:space:]]+if=)'; then
  if is_antigravity_payload "$PAYLOAD"; then
    printf '{"decision":"deny","reason":"Blocked by SkillFlow Dangerous Shell Guard: destructive command pattern matched."}\n'
    exit 0
  fi
  printf '{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"Blocked by SkillFlow Dangerous Shell Guard: destructive command pattern matched."}}\n'
  echo "Blocked by SkillFlow Dangerous Shell Guard: destructive command detected." >&2
  exit 2
fi
exit 0
`,
				"dangerous-shell-guard.ps1": `$payload = [Console]::In.ReadToEnd()
$checkTarget = $payload
$parsedJson = $null
try {
  if ($payload.Trim()) {
    $parsedJson = $payload | ConvertFrom-Json
    $cmdText = $null
    if ($parsedJson.tool_input -and $parsedJson.tool_input.command) { $cmdText = [string]$parsedJson.tool_input.command }
    elseif ($parsedJson.toolCall -and $parsedJson.toolCall.args -and $parsedJson.toolCall.args.CommandLine) { $cmdText = [string]$parsedJson.toolCall.args.CommandLine }
    elseif ($parsedJson.toolCall -and $parsedJson.toolCall.args -and $parsedJson.toolCall.args.command) { $cmdText = [string]$parsedJson.toolCall.args.command }
    elseif ($parsedJson.command) { $cmdText = [string]$parsedJson.command }
    if ($cmdText) { $checkTarget = $cmdText }
  }
} catch {}
if ($checkTarget -imatch '(rm\s+-rf\s+/(\s|["'']|$)|git\s+push\s+.*(--force|-f)\s+.*(main|master)|curl\s.*\|\s*(sh|bash)|wget\s.*\|\s*(sh|bash)|mkfs\.|dd\s+if=|Remove-Item\s+.*-Recurse.*-Force\s+[A-Z]:\\)') {
  $isAntigravity = $false
  if ($parsedJson) {
    $props = $parsedJson.PSObject.Properties.Name
    if (($props -contains 'conversationId') -and -not ($props -contains 'session_id') -and -not ($props -contains 'transcript_path')) {
      $isAntigravity = $true
    }
  }
  if ($isAntigravity) {
    Write-Output '{"decision":"deny","reason":"Blocked by SkillFlow Dangerous Shell Guard: destructive command pattern matched."}'
    exit 0
  }
  Write-Output '{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"Blocked by SkillFlow Dangerous Shell Guard: destructive command pattern matched."}}'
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
FILE_PATH=""
if command -v jq >/dev/null 2>&1; then
  FILE_PATH="$(printf '%s' "$PAYLOAD" | jq -r '(.tool_input.file_path // .toolCall.args.Path // .toolCall.args.TargetFile // .toolCall.args.AbsolutePath // empty)' 2>/dev/null || true)"
elif command -v node >/dev/null 2>&1; then
  FILE_PATH="$(printf '%s' "$PAYLOAD" | node -e 'const fs=require("fs");try{const o=JSON.parse(fs.readFileSync(0,"utf8"));const p=o?.tool_input?.file_path??o?.toolCall?.args?.Path??o?.toolCall?.args?.TargetFile??o?.toolCall?.args?.AbsolutePath??"";if(typeof p==="string")process.stdout.write(p);}catch{}' 2>/dev/null || true)"
elif command -v python3 >/dev/null 2>&1; then
  FILE_PATH="$(printf '%s' "$PAYLOAD" | python3 -c 'import json,sys
try:
 o=json.load(sys.stdin)
 a=(o.get("toolCall") or {}).get("args") or {}
 p=(o.get("tool_input") or {}).get("file_path") or a.get("Path") or a.get("TargetFile") or a.get("AbsolutePath") or ""
 if isinstance(p,str): sys.stdout.write(p)
except Exception: pass' 2>/dev/null || true)"
else
  FILE_PATH="$(printf '%s' "$PAYLOAD" | sed -n 's/.*"file_path"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)"
fi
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
		{
			ID:               "preset-auto-cross-review",
			Name:             "Auto Cross-Model Review Loop",
			Description:      "On agent stop, automatically invokes an independent read-only cross-model reviewer (Claude <-> Codex / OpenCode) on the current git diff and blocks with exit 2 until LGTM or max rounds.",
			Category:         "Review",
			SecurityBlocking: false,
			Hook: Hook{
				ID:          "auto-cross-review",
				Name:        "Auto Cross-Model Review Loop",
				Description: "Demonstrates a full autonomous review-fix loop on stop hooks: detects git diff, optionally injects a SkillFlow SKILL.md, runs an independent cross-model read-only reviewer, and returns exit 2 with actionable findings until LGTM (fail-open on CLI/network errors, capped by max rounds and diff hash cache).",
				Category:    "Review",
				Enabled:     true,
				Event:       EventStop,
				Handler: HookHandler{
					Type:       HandlerCommand,
					Command:    `sh "${HOOK_DIR}/scripts/auto-cross-review.sh"`,
					TimeoutSec: 300,
				},
				Env: map[string]string{
					"SF_REVIEW_RUNNER":         "auto",
					"SF_REVIEW_SKILL":          "",
					"SF_REVIEW_MAX_ROUNDS":     "3",
					"SF_REVIEW_MIN_DIFF_BYTES": "100",
				},
				Tags: []string{"review", "cross-model", "loop", "automation"},
			},
			Scripts: map[string]string{
				"auto-cross-review.sh": `#!/bin/sh
set -eu

# 1. Recursion guard: child reviewer sessions must exit immediately.
if [ "${SF_IN_REVIEW_HOOK:-0}" = "1" ]; then
  exit 0
fi

PAYLOAD="$(cat)"

# Best-effort extraction of cwd and session_id from hook stdin JSON.
HOOK_CWD="$(printf '%s' "$PAYLOAD" | sed -n 's/.*"cwd"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)"
if [ -n "$HOOK_CWD" ] && [ -d "$HOOK_CWD" ]; then
  cd "$HOOK_CWD"
fi

# 2. Fast exit if not in a git repository.
if ! git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  exit 0
fi

REPO_ROOT="$(git rev-parse --show-toplevel 2>/dev/null || pwd)"
BRANCH="$(git rev-parse --abbrev-ref HEAD 2>/dev/null || echo detached)"

# Collect current uncommitted diff (tracked changes + staged changes).
if git rev-parse --verify HEAD >/dev/null 2>&1; then
  DIFF_CONTENT="$(git diff HEAD 2>/dev/null || true)"
else
  DIFF_CONTENT="$(git diff --cached 2>/dev/null || true)
$(git diff 2>/dev/null || true)"
fi

DIFF_BYTES="$(printf '%s' "$DIFF_CONTENT" | wc -c | tr -d '[:space:]')"
MIN_BYTES="${SF_REVIEW_MIN_DIFF_BYTES:-100}"
case "$MIN_BYTES" in
  ''|*[!0-9]*) MIN_BYTES=100 ;;
esac
if [ "$DIFF_BYTES" -lt "$MIN_BYTES" ]; then
  exit 0
fi

hash_str() {
  if command -v sha256sum >/dev/null 2>&1; then
    printf '%s' "$1" | sha256sum | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    printf '%s' "$1" | shasum -a 256 | awk '{print $1}'
  else
    printf '%s' "$1" | cksum | awk '{print $1}'
  fi
}

SESSION_ID="$(printf '%s' "$PAYLOAD" | sed -n 's/.*"session_id"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)"
if [ -z "$SESSION_ID" ]; then
  SESSION_ID="$(printf '%s' "$PAYLOAD" | sed -n 's/.*"sessionID"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)"
fi
if [ -z "$SESSION_ID" ]; then
  SESSION_ID="$(printf '%s' "$PAYLOAD" | sed -n 's/.*"conversationId"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)"
fi
is_antigravity_payload() {
  if command -v jq >/dev/null 2>&1; then
    printf '%s' "$1" | jq -e 'type == "object" and has("conversationId") and (has("session_id") | not) and (has("transcript_path") | not)' >/dev/null 2>&1
    return $?
  elif command -v node >/dev/null 2>&1; then
    printf '%s' "$1" | node -e 'const fs=require("fs");try{const o=JSON.parse(fs.readFileSync(0,"utf8"));process.exit(o&&typeof o==="object"&&!Array.isArray(o)&&Object.prototype.hasOwnProperty.call(o,"conversationId")&&!Object.prototype.hasOwnProperty.call(o,"session_id")&&!Object.prototype.hasOwnProperty.call(o,"transcript_path")?0:1)}catch{process.exit(1)}'
    return $?
  elif command -v python3 >/dev/null 2>&1; then
    printf '%s' "$1" | python3 -c 'import json,sys; o=json.load(sys.stdin); sys.exit(0 if isinstance(o,dict) and "conversationId" in o and "session_id" not in o and "transcript_path" not in o else 1)' 2>/dev/null
    return $?
  fi
  printf '%s' "$1" | grep -Eq '(\{|,)[[:space:]]*"conversationId"[[:space:]]*:[[:space:]]*"' \
    && printf '%s' "$1" | grep -Eq '(\{|,)[[:space:]]*"hookEventName"[[:space:]]*:[[:space:]]*"(PreToolUse|PostToolUse|Stop|SessionStart|PreInvocation|PostInvocation)"'
}
IS_ANTIGRAVITY=0
if is_antigravity_payload "$PAYLOAD"; then
  IS_ANTIGRAVITY=1
fi
STATE_KEY="$(hash_str "${REPO_ROOT}|${BRANCH}|${SESSION_ID}")"
DIFF_HASH="$(hash_str "$DIFF_CONTENT")"

STATE_DIR="${SF_REVIEW_STATE_DIR:-${TMPDIR:-/tmp}/sf-cross-review}"
mkdir -p "$STATE_DIR"
APPROVED_FILE="$STATE_DIR/${STATE_KEY}.approved"
ROUND_FILE="$STATE_DIR/${STATE_KEY}.round"

# 3. Skip if this exact diff already passed review.
if [ -f "$APPROVED_FILE" ] && [ "$(cat "$APPROVED_FILE" 2>/dev/null || true)" = "$DIFF_HASH" ]; then
  exit 0
fi

# 4. Enforce max review rounds to prevent infinite loops.
MAX_ROUNDS="${SF_REVIEW_MAX_ROUNDS:-3}"
case "$MAX_ROUNDS" in
  ''|*[!0-9]*) MAX_ROUNDS=3 ;;
esac
ROUND=0
if [ -f "$ROUND_FILE" ]; then
  ROUND="$(cat "$ROUND_FILE" 2>/dev/null || echo 0)"
  case "$ROUND" in
    ''|*[!0-9]*) ROUND=0 ;;
  esac
fi
if [ "$ROUND" -ge "$MAX_ROUNDS" ]; then
  echo "[SkillFlow Auto Cross-Review] Reached max rounds ($MAX_ROUNDS); allowing session to stop." >&2
  exit 0
fi

# 5. Optional SkillFlow skill injection (SF_REVIEW_SKILL = skill name or SKILL.md path).
SKILL_TEXT=""
if [ -n "${SF_REVIEW_SKILL:-}" ]; then
  SKILL_FILE=""
  for cand in \
    "$SF_REVIEW_SKILL" \
    "$SF_REVIEW_SKILL/SKILL.md" \
    "${HOME:-}/.claude/skills/$SF_REVIEW_SKILL/SKILL.md" \
    "${HOME:-}/.codex/skills/$SF_REVIEW_SKILL/SKILL.md" \
    "${HOME:-}/.config/opencode/skills/$SF_REVIEW_SKILL/SKILL.md" \
    "${HOME:-}/.gemini/skills/$SF_REVIEW_SKILL/SKILL.md" \
    "${HOME:-}/.copilot/skills/$SF_REVIEW_SKILL/SKILL.md"; do
    if [ -n "$cand" ] && [ -f "$cand" ]; then
      SKILL_FILE="$cand"
      break
    fi
  done
  if [ -n "$SKILL_FILE" ]; then
    SKILL_TEXT="$(cat "$SKILL_FILE" 2>/dev/null || true)"
  fi
fi

# 6. Detect writer agent and select a cross-model reviewer CLI.
WRITER="unknown"
if [ "$IS_ANTIGRAVITY" -eq 1 ]; then
  WRITER="antigravity"
elif [ -n "${CLAUDECODE:-}" ] || [ -n "${CLAUDE_CODE_ENTRYPOINT:-}" ] || [ -n "${CLAUDE_PROJECT_DIR:-}" ] || printf '%s' "$PAYLOAD" | grep -q '"transcript_path"'; then
  WRITER="claude"
elif [ -n "${CODEX_CI:-}" ] || [ -n "${CODEX_THREAD_ID:-}" ] || [ -n "${CODEX_SANDBOX:-}" ]; then
  WRITER="codex"
elif [ -n "${OPENCODE:-}" ] || printf '%s' "$PAYLOAD" | grep -q '"session.idle"'; then
  WRITER="opencode"
fi

RUNNER=""
REQ_RUNNER="${SF_REVIEW_RUNNER:-auto}"
if [ -n "${SF_REVIEW_CMD:-}" ]; then
  RUNNER="custom"
elif [ "$REQ_RUNNER" != "auto" ]; then
  if command -v "$REQ_RUNNER" >/dev/null 2>&1; then
    RUNNER="$REQ_RUNNER"
  fi
else
  case "$WRITER" in
    claude)
      for cand in codex opencode claude; do
        if command -v "$cand" >/dev/null 2>&1; then RUNNER="$cand"; break; fi
      done
      ;;
    codex)
      for cand in claude opencode codex; do
        if command -v "$cand" >/dev/null 2>&1; then RUNNER="$cand"; break; fi
      done
      ;;
    *)
      for cand in codex claude opencode; do
        if command -v "$cand" >/dev/null 2>&1; then RUNNER="$cand"; break; fi
      done
      ;;
  esac
fi

if [ -z "$RUNNER" ]; then
  echo "[SkillFlow Auto Cross-Review] No supported reviewer CLI (codex/claude/opencode) found in PATH; skipping (fail-open)." >&2
  exit 0
fi

# Truncate very large diffs safely to 64 KiB for prompt stability.
DIFF_SNIPPET="$(printf '%s' "$DIFF_CONTENT" | head -c 65536)"

PROMPT_FILE="$(mktemp "${STATE_DIR}/prompt.XXXXXX")"
OUT_FILE="$(mktemp "${STATE_DIR}/out.XXXXXX")"
trap 'rm -f "$PROMPT_FILE" "$OUT_FILE"' EXIT

{
  printf '%s\n' "You are an independent, read-only code reviewer running in an automated review-fix loop."
  printf '%s\n' "Review ONLY for concrete bugs, logic flaws, security vulnerabilities, race conditions, broken edge cases, or missing critical error handling."
  printf '%s\n' "Do NOT report formatting, naming preferences, or subjective style nits."
  printf '%s\n' "Output contract:"
  printf '%s\n' "- If there are NO blocking issues, output ONLY the single word: LGTM"
  printf '%s\n' "- Otherwise, output concise bullet points listing file path, concrete defect, and required fix."
  if [ -n "$SKILL_TEXT" ]; then
    printf '\n--- Review Skill Guidelines (%s) ---\n%s\n' "$SF_REVIEW_SKILL" "$SKILL_TEXT"
  fi
  printf '\n--- Git Diff (%s) ---\n%s\n' "$BRANCH" "$DIFF_SNIPPET"
} >"$PROMPT_FILE"

# 7. Run isolated read-only reviewer (fail-open on infra/CLI errors).
REVIEW_STATUS=0
case "$RUNNER" in
  custom)
    SF_IN_REVIEW_HOOK=1 sh -c "$SF_REVIEW_CMD" <"$PROMPT_FILE" >"$OUT_FILE" 2>/dev/null || REVIEW_STATUS=$?
    ;;
  codex)
    SF_IN_REVIEW_HOOK=1 codex exec --sandbox read-only - <"$PROMPT_FILE" >"$OUT_FILE" 2>/dev/null || REVIEW_STATUS=$?
    ;;
  claude)
    SF_IN_REVIEW_HOOK=1 claude -p --no-session-persistence --tools "" <"$PROMPT_FILE" >"$OUT_FILE" 2>/dev/null || REVIEW_STATUS=$?
    ;;
  opencode)
    SF_IN_REVIEW_HOOK=1 opencode run "$(cat "$PROMPT_FILE")" >"$OUT_FILE" 2>/dev/null || REVIEW_STATUS=$?
    ;;
esac

if [ "$REVIEW_STATUS" -ne 0 ]; then
  echo "[SkillFlow Auto Cross-Review] Reviewer ($RUNNER) exited with status $REVIEW_STATUS; skipping (fail-open)." >&2
  exit 0
fi

REVIEW_OUT="$(cat "$OUT_FILE" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')"
if [ -z "$REVIEW_OUT" ]; then
  echo "[SkillFlow Auto Cross-Review] Reviewer ($RUNNER) returned empty output; skipping (fail-open)." >&2
  exit 0
fi

# 8. LGTM -> cache approved diff hash and allow stop.
FIRST_LINE="$(printf '%s\n' "$REVIEW_OUT" | sed '/^[[:space:]]*$/d' | head -n 1 | tr '[:lower:]' '[:upper:]' | sed 's/[.!]*$//')"
LINE_COUNT="$(printf '%s\n' "$REVIEW_OUT" | sed '/^[[:space:]]*$/d' | wc -l | tr -d '[:space:]')"
if [ "$LINE_COUNT" -eq 1 ] && [ "$FIRST_LINE" = "LGTM" ]; then
  printf '%s' "$DIFF_HASH" >"$APPROVED_FILE"
  printf '0' >"$ROUND_FILE"
  exit 0
fi

# 9. Blocking findings -> increment round and return agent-specific continuation signal.
NEXT_ROUND=$((ROUND + 1))
printf '%s' "$NEXT_ROUND" >"$ROUND_FILE"
MSG="[SkillFlow Auto Cross-Review ($NEXT_ROUND/$MAX_ROUNDS via $RUNNER)] Please resolve the following review findings before finishing:

$REVIEW_OUT"
if [ "$IS_ANTIGRAVITY" -eq 1 ]; then
  # Antigravity Stop hook requires exit 0 + strict RFC-8259 camelCase JSON {"decision":"continue","reason":"..."}.
  # Use jq / node / python3 when available for full control-char & backslash safety across BSD/GNU platforms,
  # falling back to portable POSIX tr + sed + awk (which handles backslashes identically on BSD and GNU).
  if command -v jq >/dev/null 2>&1; then
    printf '%s' "$MSG" | jq -Rsc '{decision:"continue",reason:.}'
  elif command -v node >/dev/null 2>&1; then
    printf '%s' "$MSG" | node -e 'let s="";process.stdin.setEncoding("utf8");process.stdin.on("data",d=>s+=d);process.stdin.on("end",()=>process.stdout.write(JSON.stringify({decision:"continue",reason:s})+"\n"));'
  elif command -v python3 >/dev/null 2>&1; then
    printf '%s' "$MSG" | python3 -c 'import json,sys; print(json.dumps({"decision":"continue","reason":sys.stdin.read()}, ensure_ascii=False))'
  else
    ESC_MSG="$(printf '%s' "$MSG" \
      | tr -d '\000-\010\013\014\016-\037' \
      | sed 's/\\/\\\\/g; s/"/\\"/g' \
      | awk 'BEGIN{first=1}{gsub(/\r/,""); gsub(/\t/,"\\t"); if(!first) printf "%s", "\\n"; printf "%s",$0; first=0}')"
    printf '{"decision":"continue","reason":"%s"}\n' "$ESC_MSG"
  fi
  exit 0
fi
printf '%s\n' "$MSG" >&2
exit 2
`,
				"auto-cross-review.ps1": `$ErrorActionPreference = 'Stop'

# 1. Recursion guard
if ($env:SF_IN_REVIEW_HOOK -eq '1') { exit 0 }

$payload = [Console]::In.ReadToEnd()
$sessionId = ''
$isAntigravity = $false
try {
  if ($payload.Trim()) {
    $json = $payload | ConvertFrom-Json
    if ($json.cwd -and (Test-Path -LiteralPath $json.cwd -PathType Container)) {
      Set-Location -LiteralPath $json.cwd
    }
    if ($json.session_id) { $sessionId = [string]$json.session_id }
    elseif ($json.sessionID) { $sessionId = [string]$json.sessionID }
    elseif ($json.conversationId) { $sessionId = [string]$json.conversationId }
    $props = $json.PSObject.Properties.Name
    if (($props -contains 'conversationId') -and -not ($props -contains 'session_id') -and -not ($props -contains 'transcript_path')) {
      $isAntigravity = $true
    }
  }
} catch {}

# 2. Fast exit outside git repo or small diff
& git rev-parse --is-inside-work-tree 2>$null | Out-Null
if ($LASTEXITCODE -ne 0) { exit 0 }

$repoRoot = (& git rev-parse --show-toplevel 2>$null)
if (-not $repoRoot) { $repoRoot = (Get-Location).Path }
$branch = (& git rev-parse --abbrev-ref HEAD 2>$null)
if (-not $branch) { $branch = 'detached' }

& git rev-parse --verify HEAD 2>$null | Out-Null
if ($LASTEXITCODE -eq 0) {
  $diffContent = (& git diff HEAD 2>$null) -join [Environment]::NewLine
} else {
  $diffContent = ((& git diff --cached 2>$null) -join [Environment]::NewLine) + [Environment]::NewLine + ((& git diff 2>$null) -join [Environment]::NewLine)
}

$minBytes = 100
if ($env:SF_REVIEW_MIN_DIFF_BYTES -match '^\d+$') { $minBytes = [int]$env:SF_REVIEW_MIN_DIFF_BYTES }
if ([System.Text.Encoding]::UTF8.GetByteCount($diffContent) -lt $minBytes) { exit 0 }

function Get-Sha256Hex([string]$text) {
  $sha = [System.Security.Cryptography.SHA256]::Create()
  try {
    $bytes = [System.Text.Encoding]::UTF8.GetBytes($text)
    return ([BitConverter]::ToString($sha.ComputeHash($bytes))).Replace('-', '').ToLowerInvariant()
  } finally { $sha.Dispose() }
}

$stateKey = Get-Sha256Hex "$repoRoot|$branch|$sessionId"
$diffHash = Get-Sha256Hex $diffContent
$stateDir = if ($env:SF_REVIEW_STATE_DIR) { $env:SF_REVIEW_STATE_DIR } else { Join-Path ([System.IO.Path]::GetTempPath()) 'sf-cross-review' }
New-Item -ItemType Directory -Force -Path $stateDir | Out-Null
$approvedFile = Join-Path $stateDir "$stateKey.approved"
$roundFile = Join-Path $stateDir "$stateKey.round"

# 3. Skip already-approved diff
if ((Test-Path -LiteralPath $approvedFile) -and ((Get-Content -LiteralPath $approvedFile -Raw).Trim() -eq $diffHash)) {
  exit 0
}

# 4. Enforce max rounds
$maxRounds = 3
if ($env:SF_REVIEW_MAX_ROUNDS -match '^\d+$') { $maxRounds = [int]$env:SF_REVIEW_MAX_ROUNDS }
$round = 0
if (Test-Path -LiteralPath $roundFile) {
  $rawRound = (Get-Content -LiteralPath $roundFile -Raw).Trim()
  if ($rawRound -match '^\d+$') { $round = [int]$rawRound }
}
if ($round -ge $maxRounds) {
  [Console]::Error.WriteLine("[SkillFlow Auto Cross-Review] Reached max rounds ($maxRounds); allowing session to stop.")
  exit 0
}

# 5. Optional SkillFlow skill injection
$skillText = ''
if ($env:SF_REVIEW_SKILL) {
  $s = $env:SF_REVIEW_SKILL
  $candidates = @(
    $s,
    (Join-Path $s 'SKILL.md'),
    (Join-Path $HOME ".claude/skills/$s/SKILL.md"),
    (Join-Path $HOME ".codex/skills/$s/SKILL.md"),
    (Join-Path $HOME ".config/opencode/skills/$s/SKILL.md"),
    (Join-Path $HOME ".gemini/skills/$s/SKILL.md"),
    (Join-Path $HOME ".copilot/skills/$s/SKILL.md")
  )
  foreach ($cand in $candidates) {
    if ($cand -and (Test-Path -LiteralPath $cand -PathType Leaf)) {
      $skillText = Get-Content -LiteralPath $cand -Raw
      break
    }
  }
}

# 6. Select cross-model reviewer
$writer = 'unknown'
if ($isAntigravity) {
  $writer = 'antigravity'
} elseif ($env:CLAUDECODE -or $env:CLAUDE_CODE_ENTRYPOINT -or $env:CLAUDE_PROJECT_DIR -or ($payload -match '"transcript_path"')) {
  $writer = 'claude'
} elseif ($env:CODEX_CI -or $env:CODEX_THREAD_ID -or $env:CODEX_SANDBOX) {
  $writer = 'codex'
} elseif ($env:OPENCODE -or ($payload -match '"session\.idle"')) {
  $writer = 'opencode'
}

$runner = ''
$reqRunner = if ($env:SF_REVIEW_RUNNER) { $env:SF_REVIEW_RUNNER } else { 'auto' }
if ($env:SF_REVIEW_CMD) {
  $runner = 'custom'
} elseif ($reqRunner -ne 'auto') {
  if (Get-Command $reqRunner -ErrorAction SilentlyContinue) { $runner = $reqRunner }
} else {
  $order = switch ($writer) {
    'claude' { @('codex', 'opencode', 'claude') }
    'codex'  { @('claude', 'opencode', 'codex') }
    default  { @('codex', 'claude', 'opencode') }
  }
  foreach ($cand in $order) {
    if (Get-Command $cand -ErrorAction SilentlyContinue) { $runner = $cand; break }
  }
}

if (-not $runner) {
  [Console]::Error.WriteLine('[SkillFlow Auto Cross-Review] No supported reviewer CLI (codex/claude/opencode) found in PATH; skipping (fail-open).')
  exit 0
}

$diffSnippet = if ($diffContent.Length -gt 65536) { $diffContent.Substring(0, 65536) } else { $diffContent }
$promptLines = @(
  'You are an independent, read-only code reviewer running in an automated review-fix loop.',
  'Review ONLY for concrete bugs, logic flaws, security vulnerabilities, race conditions, broken edge cases, or missing critical error handling.',
  'Do NOT report formatting, naming preferences, or subjective style nits.',
  'Output contract:',
  '- If there are NO blocking issues, output ONLY the single word: LGTM',
  '- Otherwise, output concise bullet points listing file path, concrete defect, and required fix.'
)
if ($skillText) {
  $promptLines += ''
  $promptLines += "--- Review Skill Guidelines ($($env:SF_REVIEW_SKILL)) ---"
  $promptLines += $skillText
}
$promptLines += ''
$promptLines += "--- Git Diff ($branch) ---"
$promptLines += $diffSnippet
$nl = [Environment]::NewLine
$prompt = $promptLines -join $nl

# 7. Run isolated read-only reviewer (fail-open on infra errors)
$env:SF_IN_REVIEW_HOOK = '1'
$reviewOut = ''
$exitCode = 0
try {
  switch ($runner) {
    'custom' {
      $reviewOut = ($prompt | & pwsh -NoProfile -Command $env:SF_REVIEW_CMD 2>$null) -join $nl
      $exitCode = $LASTEXITCODE
    }
    'codex' {
      $reviewOut = ($prompt | & codex exec --sandbox read-only - 2>$null) -join $nl
      $exitCode = $LASTEXITCODE
    }
    'claude' {
      $reviewOut = ($prompt | & claude -p --no-session-persistence --tools '' 2>$null) -join $nl
      $exitCode = $LASTEXITCODE
    }
    'opencode' {
      $reviewOut = (& opencode run $prompt 2>$null) -join $nl
      $exitCode = $LASTEXITCODE
    }
  }
} catch {
  $exitCode = 1
}

if ($exitCode -ne 0 -or -not $reviewOut.Trim()) {
  [Console]::Error.WriteLine("[SkillFlow Auto Cross-Review] Reviewer ($runner) failed or returned empty output; skipping (fail-open).")
  exit 0
}

$trimmed = $reviewOut.Trim()
$nonEmpty = @($trimmed -split '\r?\n' | Where-Object { $_.Trim() -ne '' })
if ($nonEmpty.Count -eq 1 -and ($nonEmpty[0].Trim().TrimEnd('.', '!').ToUpperInvariant() -eq 'LGTM')) {
  Set-Content -LiteralPath $approvedFile -Value $diffHash -NoNewline
  Set-Content -LiteralPath $roundFile -Value '0' -NoNewline
  exit 0
}

$nextRound = $round + 1
Set-Content -LiteralPath $roundFile -Value "$nextRound" -NoNewline
$msg = "[SkillFlow Auto Cross-Review ($nextRound/$maxRounds via $runner)] Please resolve the following review findings before finishing:" + $nl + $nl + $trimmed
if ($isAntigravity) {
  Write-Output (@{ decision = 'continue'; reason = $msg } | ConvertTo-Json -Compress)
  exit 0
}
[Console]::Error.WriteLine($msg)
exit 2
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
