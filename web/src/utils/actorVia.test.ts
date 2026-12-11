import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { actorWithVia, eventVia, isViaAgent } from './actorVia.ts'

describe('isViaAgent', () => {
  it('is true only for local agent marks', () => {
    assert.equal(isViaAgent('local_agent'), true)
    assert.equal(isViaAgent(''), false)
    assert.equal(isViaAgent(undefined), false)
    assert.equal(isViaAgent('something_else'), false)
  })
})

describe('eventVia', () => {
  it('prefers actor_via, then metadata.via', () => {
    assert.equal(eventVia({ actor_via: 'local_agent' }), 'local_agent')
    assert.equal(eventVia({ metadata: { via: 'local_agent' } }), 'local_agent')
    assert.equal(eventVia({ metadata: { via: 3 } }), '')
    assert.equal(eventVia({}), '')
  })
})

describe('actorWithVia', () => {
  it('marks names acted for by an agent', () => {
    assert.equal(actorWithVia('Ada', 'local_agent'), 'Ada (via AI agent)')
    assert.equal(actorWithVia('Ada', ''), 'Ada')
    assert.equal(actorWithVia('  ', 'local_agent'), '')
    assert.equal(actorWithVia(undefined, 'local_agent'), '')
  })
})
