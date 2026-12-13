import test from 'node:test'
import assert from 'node:assert/strict'
import { createBackendClient, BackendClientError } from '../.tmp-tests/src/lib/backendClient.js'

test('backend client caches runtime config across calls', async () => {
  let configCalls = 0
  const requests = []
  const client = createBackendClient({
    getConfig: async () => {
      configCalls += 1
      return { baseUrl: 'http://127.0.0.1:9999', token: 'secret' }
    },
    fetchImpl: async (url, init) => {
      requests.push({ url, init })
      return new Response(JSON.stringify({ ok: true, result: ['done'] }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      })
    },
  })

  await client.invoke('ListSkills')
  await client.invoke('ListCategories')

  assert.equal(configCalls, 1)
  assert.equal(requests.length, 2)
  assert.equal(requests[0].url, 'http://127.0.0.1:9999/invoke')
  assert.equal(requests[0].init.headers['X-SkillFlow-Token'], 'secret')
})

test('backend client sends method and params payload', async () => {
  let requestBody = null
  const client = createBackendClient({
    getConfig: async () => ({ baseUrl: 'http://127.0.0.1:9999', token: 'secret' }),
    fetchImpl: async (_url, init) => {
      requestBody = JSON.parse(init.body)
      return new Response(JSON.stringify({ ok: true, result: { success: true } }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      })
    },
  })

  const result = await client.invoke('MoveSkillCategory', 'skill-1', 'Tools')

  assert.deepEqual(requestBody, {
    method: 'MoveSkillCategory',
    params: ['skill-1', 'Tools'],
  })
  assert.deepEqual(result, { success: true })
})

test('backend client maps daemon errors to stable exceptions', async () => {
  const client = createBackendClient({
    getConfig: async () => ({ baseUrl: 'http://127.0.0.1:9999', token: 'secret' }),
    fetchImpl: async () => new Response(JSON.stringify({ ok: false, error: 'boom' }), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    }),
  })

  await assert.rejects(
    () => client.invoke('BackupNow'),
    (error) => {
      assert.equal(error instanceof BackendClientError, true)
      assert.equal(error.message, 'boom')
      assert.equal(error.status, 200)
      return true
    },
  )
})

test('backend client does not cache a rejected config promise', async () => {
  let configCalls = 0
  const client = createBackendClient({
    getConfig: async () => {
      configCalls += 1
      if (configCalls === 1) throw new Error('daemon not ready')
      return { baseUrl: 'http://127.0.0.1:9999', token: 'secret' }
    },
    fetchImpl: async () => new Response(JSON.stringify({ ok: true, result: [] }), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    }),
    configRetryDelaysMs: [],
  })

  await assert.rejects(() => client.invoke('ListSkills'), /daemon not ready/)
  // The failure must not poison later calls: the next invoke re-resolves.
  const result = await client.invoke('ListSkills')
  assert.deepEqual(result, [])
  assert.equal(configCalls, 2)
})

test('backend client retries transient config failures during startup', async () => {
  let configCalls = 0
  const client = createBackendClient({
    getConfig: async () => {
      configCalls += 1
      if (configCalls < 3) throw new Error('endpoint file missing')
      return { baseUrl: 'http://127.0.0.1:9999', token: 'secret' }
    },
    fetchImpl: async () => new Response(JSON.stringify({ ok: true, result: ['ok'] }), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    }),
    configRetryDelaysMs: [0, 0, 0],
  })

  const result = await client.invoke('ListSkills')
  assert.deepEqual(result, ['ok'])
  assert.equal(configCalls, 3)
})

test('backend client re-resolves config after a network failure', async () => {
  let configCalls = 0
  let fetchCalls = 0
  const client = createBackendClient({
    getConfig: async () => {
      configCalls += 1
      return { baseUrl: `http://127.0.0.1:${9990 + configCalls}`, token: 'secret' }
    },
    fetchImpl: async (url) => {
      fetchCalls += 1
      if (fetchCalls === 1) throw new TypeError('fetch failed')
      return new Response(JSON.stringify({ ok: true, result: url }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      })
    },
    configRetryDelaysMs: [],
  })

  await assert.rejects(() => client.invoke('ListSkills'), /fetch failed/)
  const result = await client.invoke('ListSkills')
  // Second call must use a freshly resolved endpoint (daemon may have restarted).
  assert.equal(result, 'http://127.0.0.1:9992/invoke')
  assert.equal(configCalls, 2)
})
