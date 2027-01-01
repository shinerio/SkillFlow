package adapters

import (
	"net/url"
	"path/filepath"
	"strings"

	"github.com/shinerio/skillflow/core/hookcatalog/domain"
)

// nativeEntry represents one flattened hook rule in a target agent's config file.
type nativeEntry struct {
	NativeEvent string
	Matcher     string
	HandlerType domain.HookHandlerType
	Target      string // materialized command | url | prompt
	SafeTarget  string // secret-redacted target for ManagedSignature.Target & conflict summaries
	Signature   string
	RawObject   any
	HookID      string
	HookName    string
}

type reconcileOutcome struct {
	KeptUnmanaged  []nativeEntry
	DesiredToWrite []nativeEntry
	NextManaged    []domain.ManagedSignature
	Conflicts      []domain.DriftConflict
	RemovedCount   int
	HasChanges     bool
}

// planSurgicalReconcile performs zero-intrusion signature-based reconciliation:
//  1. Preserves existing entries and signatures for hook IDs in preserveHookIDs
//     (e.g. hooks skipped because Master Password Vault is locked).
//  2. Removes existing entries matching non-preserved prevManaged signatures verbatim.
//  3. Detects drifted entries (a prevManaged signature missing verbatim, while an
//     unmanaged entry on the same NativeEvent has a strong target-level similarity):
//     - Without forceOverwrite: reports DriftConflict, preserves user edit, retains
//       the previous signature in NextManaged, and skips writing the conflicting hook.
//     - With forceOverwrite: removes the drifted entry and replaces it.
//  4. Preserves all other unmanaged user entries untouched.
func planSurgicalReconcile(
	agentName string,
	existing []nativeEntry,
	desired []nativeEntry,
	prevManaged []domain.ManagedSignature,
	preserveHookIDs []string,
	forceOverwrite bool,
) reconcileOutcome {
	preserveSet := make(map[string]bool, len(preserveHookIDs))
	for _, id := range preserveHookIDs {
		if strings.TrimSpace(id) != "" {
			preserveSet[strings.TrimSpace(id)] = true
		}
	}

	prevBySig := make(map[string]domain.ManagedSignature, len(prevManaged))
	for _, m := range prevManaged {
		if m.Signature != "" {
			prevBySig[m.Signature] = m
		}
	}

	desiredByHookID := make(map[string]nativeEntry, len(desired))
	for _, d := range desired {
		desiredByHookID[d.HookID] = d
	}

	matchedPrevSigs := make(map[string]bool, len(prevManaged))
	removedSigCounts := make(map[string]int)
	preservedManaged := make([]domain.ManagedSignature, 0)
	preservedSigSeen := map[string]bool{}
	unmanaged := make([]nativeEntry, 0, len(existing))
	removedCount := 0

	for _, ex := range existing {
		if pm, isPrev := prevBySig[ex.Signature]; isPrev {
			matchedPrevSigs[ex.Signature] = true
			if preserveSet[pm.HookID] {
				// Keep vault-locked managed entry untouched in config and in NextManaged.
				unmanaged = append(unmanaged, ex)
				if !preservedSigSeen[pm.Signature] {
					preservedSigSeen[pm.Signature] = true
					preservedManaged = append(preservedManaged, pm)
				}
				continue
			}
			removedCount++
			removedSigCounts[ex.Signature]++
			continue
		}
		unmanaged = append(unmanaged, ex)
	}
	// Retain managed metadata for preserved hooks even when their on-disk entry was edited
	// (e.g. user changed a locked secret hook's timeout) so drift can still be detected once unlocked.
	for _, pm := range prevManaged {
		if preserveSet[pm.HookID] && !preservedSigSeen[pm.Signature] {
			preservedSigSeen[pm.Signature] = true
			preservedManaged = append(preservedManaged, pm)
		}
	}

	// Detect drift only for non-preserved prevManaged entries not matched verbatim.
	driftedHookIDs := make(map[string]bool)
	driftedPrevByHookID := make(map[string]domain.ManagedSignature)
	var conflicts []domain.DriftConflict
	removeUnmanagedIdx := make(map[int]bool)

	for _, prev := range prevManaged {
		if matchedPrevSigs[prev.Signature] || preserveSet[prev.HookID] {
			continue
		}
		for idx, ex := range unmanaged {
			if removeUnmanagedIdx[idx] {
				continue
			}
			// Never match another preserved managed entry as drift.
			if pm, ok := prevBySig[ex.Signature]; ok && preserveSet[pm.HookID] {
				continue
			}
			if !strings.EqualFold(ex.NativeEvent, prev.NativeEvent) {
				continue
			}
			if entriesLookSimilar(prev, ex) {
				if forceOverwrite {
					removeUnmanagedIdx[idx] = true
					removedCount++
					removedSigCounts[ex.Signature]++
				} else {
					driftedHookIDs[prev.HookID] = true
					driftedPrevByHookID[prev.HookID] = prev
					hookName := prev.HookID
					if d, ok := desiredByHookID[prev.HookID]; ok && d.HookName != "" {
						hookName = d.HookName
					}
					summaryTarget := ex.SafeTarget
					if summaryTarget == "" {
						summaryTarget = redactInlineEnvValues(ex.Target)
					}
					conflicts = append(conflicts, domain.DriftConflict{
						AgentName:       agentName,
						HookID:          prev.HookID,
						HookName:        hookName,
						NativeEvent:     prev.NativeEvent,
						ExistingSummary: summarizeTarget(ex.Matcher, summaryTarget),
						Reason:          "previously managed hook appears modified in target config; confirm force overwrite to replace it",
					})
				}
				break
			}
		}
	}

	keptUnmanaged := make([]nativeEntry, 0, len(unmanaged))
	for idx, ex := range unmanaged {
		if removeUnmanagedIdx[idx] {
			continue
		}
		keptUnmanaged = append(keptUnmanaged, ex)
	}

	existingUnmanagedSigs := make(map[string]bool, len(keptUnmanaged))
	for _, ex := range keptUnmanaged {
		existingUnmanagedSigs[ex.Signature] = true
	}

	toWrite := make([]nativeEntry, 0, len(desired))
	nextManaged := make([]domain.ManagedSignature, 0, len(desired)+len(preservedManaged)+len(driftedPrevByHookID))
	nextManaged = append(nextManaged, preservedManaged...)

	emittedDrifted := map[string]bool{}
	for _, d := range desired {
		if preserveSet[d.HookID] {
			continue
		}
		if driftedHookIDs[d.HookID] {
			if pm, ok := driftedPrevByHookID[d.HookID]; ok && !emittedDrifted[d.HookID] {
				emittedDrifted[d.HookID] = true
				nextManaged = append(nextManaged, pm)
			}
			continue
		}
		safeTarget := d.SafeTarget
		if safeTarget == "" {
			safeTarget = redactInlineEnvValues(d.Target)
		}
		sigRecord := domain.ManagedSignature{
			HookID:      d.HookID,
			NativeEvent: d.NativeEvent,
			Matcher:     d.Matcher,
			HandlerType: string(d.HandlerType),
			Target:      safeTarget,
			Signature:   d.Signature,
		}
		if existingUnmanagedSigs[d.Signature] {
			nextManaged = append(nextManaged, sigRecord)
			continue
		}
		toWrite = append(toWrite, d)
		nextManaged = append(nextManaged, sigRecord)
	}

	// Preserve drifted ManagedSignatures even when the drifted hook is being removed/disabled
	// so the user can still resolve the drift with forceOverwrite on the next push.
	for hookID, pm := range driftedPrevByHookID {
		if !emittedDrifted[hookID] {
			nextManaged = append(nextManaged, pm)
		}
	}

	// Determine whether the target config file actually changes using exact signature multiset equality.
	toWriteSigCounts := make(map[string]int, len(toWrite))
	for _, w := range toWrite {
		toWriteSigCounts[w.Signature]++
	}
	hasChanges := removedCount != len(toWrite) || len(removedSigCounts) != len(toWriteSigCounts)
	if !hasChanges {
		for sig, cnt := range toWriteSigCounts {
			if removedSigCounts[sig] != cnt {
				hasChanges = true
				break
			}
		}
	}

	return reconcileOutcome{
		KeptUnmanaged:  keptUnmanaged,
		DesiredToWrite: toWrite,
		NextManaged:    nextManaged,
		Conflicts:      conflicts,
		RemovedCount:   removedCount,
		HasChanges:     hasChanges || (removedCount > 0 && len(toWrite) == 0),
	}
}

// entriesLookSimilar checks target-level similarity only (never matching purely
// on Matcher+HandlerType, which would falsely flag unrelated user hooks).
func entriesLookSimilar(prev domain.ManagedSignature, ex nativeEntry) bool {
	if prev.HandlerType != "" && string(ex.HandlerType) != "" && !strings.EqualFold(prev.HandlerType, string(ex.HandlerType)) {
		return false
	}
	prevTarget := strings.TrimSpace(prev.Target)
	exTarget := strings.TrimSpace(ex.Target)
	if prevTarget == "" || exTarget == "" {
		return false
	}
	// Route HTTP handlers strictly through HTTP scheme+host+path comparison
	// (never script-token or substring matching across unrelated hosts).
	if strings.EqualFold(prev.HandlerType, string(domain.HandlerHTTP)) || ex.HandlerType == domain.HandlerHTTP {
		u1, err1 := url.Parse(prevTarget)
		u2, err2 := url.Parse(exTarget)
		if err1 == nil && err2 == nil && u1.Host != "" && strings.EqualFold(u1.Scheme, u2.Scheme) && strings.EqualFold(u1.Host, u2.Host) && u1.Path == u2.Path {
			return true
		}
		return false
	}
	// Unwrap inline env wrappers (POSIX `env ... sh -c '...'` and Windows `set "..." && ...`)
	// before comparing command targets so wrapped hooks match cleanly when timeout/env changes.
	unwrappedPrev := unwrapInlineEnvCommand(prevTarget)
	unwrappedEx := unwrapInlineEnvCommand(exTarget)
	if prevTarget == exTarget || unwrappedPrev == unwrappedEx {
		return true
	}
	// Match by HookID token appearing inside the command/target path.
	if prev.HookID != "" && len(prev.HookID) >= 3 && strings.Contains(unwrappedEx, prev.HookID) {
		return true
	}
	// Match by script filename (command handlers only, e.g. secret-guard.sh / check.ps1).
	if strings.EqualFold(prev.HandlerType, string(domain.HandlerCommand)) || ex.HandlerType == domain.HandlerCommand {
		prevBase := extractScriptToken(unwrappedPrev)
		exBase := extractScriptToken(unwrappedEx)
		if prevBase != "" && prevBase == exBase {
			return true
		}
	}
	return false
}

func unwrapInlineEnvCommand(cmd string) string {
	trimmed := strings.TrimSpace(cmd)
	if strings.HasPrefix(trimmed, "env ") {
		if idx := strings.Index(trimmed, " sh -c "); idx > 0 {
			inner := strings.TrimSpace(trimmed[idx+len(" sh -c "):])
			if len(inner) >= 2 && inner[0] == '\'' && inner[len(inner)-1] == '\'' {
				inner = strings.ReplaceAll(inner[1:len(inner)-1], `'\''`, `'`)
			}
			return strings.TrimSpace(inner)
		}
	}
	for strings.HasPrefix(strings.ToLower(trimmed), `set "`) {
		idx := strings.Index(trimmed, `" && `)
		if idx < 0 {
			break
		}
		trimmed = strings.TrimSpace(trimmed[idx+len(`" && `):])
	}
	return trimmed
}

func extractScriptToken(cmd string) string {
	fields := strings.Fields(cmd)
	for _, f := range fields {
		clean := strings.Trim(f, `"'`)
		if strings.Contains(clean, "/") || strings.Contains(clean, `\`) ||
			strings.HasSuffix(clean, ".sh") || strings.HasSuffix(clean, ".ps1") ||
			strings.HasSuffix(clean, ".py") || strings.HasSuffix(clean, ".js") || strings.HasSuffix(clean, ".ts") {
			base := filepath.Base(strings.ReplaceAll(clean, `\`, "/"))
			if base != "." && base != "/" && base != "" {
				return base
			}
		}
	}
	return ""
}

func summarizeTarget(matcher, target string) string {
	t := strings.TrimSpace(target)
	if len(t) > 96 {
		t = t[:93] + "..."
	}
	if matcher != "" {
		return "[" + matcher + "] " + t
	}
	return t
}

// redactInlineEnvValues masks POSIX `env KEY='...' sh -c ...` and Windows `set "KEY=..." && ...`
// assignments in summaries/signatures so secret values never leak into UI or local state.
func redactInlineEnvValues(cmd string) string {
	trimmed := strings.TrimSpace(cmd)
	if strings.HasPrefix(trimmed, "env ") {
		if idx := strings.Index(trimmed, " sh -c "); idx > 0 {
			return "env [REDACTED]" + trimmed[idx:]
		}
	}
	if strings.HasPrefix(strings.ToLower(trimmed), `set "`) {
		rest := trimmed
		redactedAny := false
		for strings.HasPrefix(strings.ToLower(rest), `set "`) {
			idx := strings.Index(rest, `" && `)
			if idx < 0 {
				break
			}
			redactedAny = true
			rest = strings.TrimSpace(rest[idx+len(`" && `):])
		}
		if redactedAny {
			return "set [REDACTED] && " + rest
		}
	}
	return trimmed
}
