import type { VaultDialogMode } from '../components/VaultDialog'
import type { VaultStatus } from './backend'

function extractErrorMessage(err: unknown): string {
  if (typeof err === 'string') return err
  if (err && typeof err === 'object' && 'message' in err) {
    return String((err as { message?: unknown }).message ?? '')
  }
  return String(err ?? '')
}

export function isVaultNotInitializedError(err: unknown): boolean {
  const msg = extractErrorMessage(err).toLowerCase()
  return msg.includes('master password vault is not initialized')
}

export function isVaultLockedError(err: unknown): boolean {
  const msg = extractErrorMessage(err).toLowerCase()
  return msg.includes('master password vault is locked')
}

export function resolveVaultPromptMode(err: unknown, status?: VaultStatus | null): VaultDialogMode | null {
  if (isVaultNotInitializedError(err)) return 'init'
  if (isVaultLockedError(err)) {
    return status && !status.initialized ? 'init' : 'unlock'
  }
  return null
}
