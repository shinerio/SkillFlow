import test from 'node:test'
import assert from 'node:assert/strict'
import * as useThemeModule from '../.tmp-tests/src/hooks/useTheme.js'

function createStorage(entries = {}) {
  return {
    getItem(key) {
      return Object.prototype.hasOwnProperty.call(entries, key) ? entries[key] : null
    },
    setItem(key, value) {
      entries[key] = String(value)
    },
    removeItem(key) {
      delete entries[key]
    },
  }
}

test('resolveInitialThemeFromStorage defaults to titanium when no saved theme exists', () => {
  assert.equal(typeof useThemeModule.resolveInitialThemeFromStorage, 'function')
  assert.equal(useThemeModule.resolveInitialThemeFromStorage(createStorage()), 'titanium')
})

test('resolveInitialThemeFromStorage prefers the current storage key', () => {
  assert.equal(
    useThemeModule.resolveInitialThemeFromStorage(createStorage({
      'skillflow-theme-v3': 'forge',
      'skillflow-theme-v2': 'dark',
      'skillflow-theme': 'light',
    })),
    'forge',
  )
})

test('resolveInitialThemeFromStorage migrates v2 dark to titanium and light themes to blueprint', () => {
  assert.equal(
    useThemeModule.resolveInitialThemeFromStorage(createStorage({
      'skillflow-theme-v2': 'dark',
    })),
    'titanium',
  )
  assert.equal(
    useThemeModule.resolveInitialThemeFromStorage(createStorage({
      'skillflow-theme-v2': 'young',
    })),
    'blueprint',
  )
  assert.equal(
    useThemeModule.resolveInitialThemeFromStorage(createStorage({
      'skillflow-theme-v2': 'sport',
    })),
    'blueprint',
  )
})

test('resolveInitialThemeFromStorage migrates legacy light to blueprint and dark to titanium', () => {
  assert.equal(
    useThemeModule.resolveInitialThemeFromStorage(createStorage({
      'skillflow-theme': 'light',
    })),
    'blueprint',
  )
  assert.equal(
    useThemeModule.resolveInitialThemeFromStorage(createStorage({
      'skillflow-theme': 'dark',
    })),
    'titanium',
  )
})

test('getThemeColorScheme maps dark industrial themes to dark and blueprint to light', () => {
  assert.equal(useThemeModule.getThemeColorScheme('titanium'), 'dark')
  assert.equal(useThemeModule.getThemeColorScheme('forge'), 'dark')
  assert.equal(useThemeModule.getThemeColorScheme('telemetry'), 'dark')
  assert.equal(useThemeModule.getThemeColorScheme('blueprint'), 'light')
})
