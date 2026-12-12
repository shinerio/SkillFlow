import test from 'node:test'
import assert from 'node:assert/strict'
import {
  extractPromptParameters,
  fillPromptParameters,
} from '../.tmp-tests/src/lib/promptParameters.js'

test('extractPromptParameters returns placeholders in first-appearance order, de-duplicated', () => {
  assert.deepEqual(
    extractPromptParameters(
      'Translate the text from {{source_language}} to {{target_language}}.\n\nTone: {{source_language}} formal.',
    ),
    [
      { placeholder: '{{source_language}}', name: 'source_language' },
      { placeholder: '{{target_language}}', name: 'target_language' },
    ],
  )
})

test('extractPromptParameters tolerates spaces inside braces', () => {
  assert.deepEqual(extractPromptParameters('Use {{ target_lang }} here'), [
    { placeholder: '{{ target_lang }}', name: 'target_lang' },
  ])
})

test('extractPromptParameters returns an empty list when there are no placeholders', () => {
  assert.deepEqual(extractPromptParameters('A plain prompt without parameters.'), [])
})

test('extractPromptParameters ignores malformed braces', () => {
  assert.deepEqual(extractPromptParameters('No {single} or {{}} or {unclosed'), [])
})

test('fillPromptParameters replaces every occurrence of each parameter', () => {
  const content = 'Translate {{source_language}} to {{target_language}}.\n\n{{source_language}} again.'
  assert.equal(
    fillPromptParameters(content, {
      source_language: 'English',
      target_language: '中文',
    }),
    'Translate English to 中文.\n\nEnglish again.',
  )
})

test('fillPromptParameters leaves missing values as their placeholders', () => {
  assert.equal(
    fillPromptParameters('Hi {{name}}, welcome to {{place}}.', { name: 'Ada' }),
    'Hi Ada, welcome to {{place}}.',
  )
})

test('fillPromptParameters normalizes CRLF before substituting', () => {
  assert.equal(
    fillPromptParameters('Hi {{name}}\r\nBye {{name}}.', { name: 'Ada' }),
    'Hi Ada\nBye Ada.',
  )
})
