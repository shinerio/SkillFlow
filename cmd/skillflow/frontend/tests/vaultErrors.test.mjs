import test from 'node:test'
import assert from 'node:assert/strict'
import {
  isVaultLockedError,
  isVaultNotInitializedError,
  resolveVaultPromptMode,
} from '../.tmp-tests/src/lib/vaultErrors.js'

test('vault error helpers classify uninitialized and locked errors', () => {
  const uninitErr = new Error('master password must be set before enabling cloud sync: master password vault is not initialized')
  const lockedErr = new Error('master password vault is locked')
  const otherErr = new Error('network timeout')

  assert.equal(isVaultNotInitializedError(uninitErr), true)
  assert.equal(isVaultLockedError(uninitErr), false)
  assert.equal(resolveVaultPromptMode(uninitErr), 'init')

  assert.equal(isVaultNotInitializedError(lockedErr), false)
  assert.equal(isVaultLockedError(lockedErr), true)
  assert.equal(resolveVaultPromptMode(lockedErr, { initialized: true, unlocked: false }), 'unlock')
  assert.equal(resolveVaultPromptMode(lockedErr, { initialized: false, unlocked: false }), 'init')

  assert.equal(resolveVaultPromptMode(otherErr), null)
})
