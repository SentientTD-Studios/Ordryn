import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { isValidExtensionStoreKey } from './extensionStoreKey.ts'

describe('isValidExtensionStoreKey', () => {
  it('accepts keys the server accepts', () => {
    for (const key of ['board', 'retro:2026-12', 'a', 'votes_by-user']) {
      assert.equal(isValidExtensionStoreKey(key), true, key)
    }
  })

  it('rejects anything that could change the request path', () => {
    for (const key of ['', '..', 'a..b', '../me', 'a/b', 'a\\b', 'a%2Fb', 'a?x=1', 'a#b', 'Board', '1abc', 'a'.repeat(65)]) {
      assert.equal(isValidExtensionStoreKey(key), false, key)
    }
  })
})
