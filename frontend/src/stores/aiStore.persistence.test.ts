// Regression tests for security.md「前端核心」:
//   correctness — deleteMessage/truncateFrom only spliced the VIEW array
//     (messages.value); the owning session's messages array was untouched, so
//     deleted messages resurrected after switchSession (which rebuilds the view
//     as copies).
//   persistence — the store saves through the incremental SaveAISessionChanges
//     API (see aiStore.test.ts's incremental persistence suite): only changed
//     sessions are sent, and quitting drains the pending set.

import { describe, it, expect, vi, beforeEach } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'

const { mockSaveAISessionChanges } = vi.hoisted(() => ({
  mockSaveAISessionChanges: vi.fn().mockResolvedValue(undefined),
}))

vi.mock('@wailsio/runtime', () => ({
  Events: { On: vi.fn(() => () => {}), Off: vi.fn() },
}))

vi.mock('../../bindings/github.com/ys-ll/uniterm/app', () => ({
  LoadAISessions: vi.fn().mockResolvedValue({ sessions: [], currentSessionId: '' }),
  SaveAISessionChanges: mockSaveAISessionChanges,
  DisableSessionOutputLog: vi.fn().mockResolvedValue(undefined),
  RegisterSessionForPanel: vi.fn().mockResolvedValue(undefined),
  UnregisterSession: vi.fn().mockResolvedValue(undefined),
  LoadLocalState: vi.fn().mockResolvedValue({}),
  SaveLocalState: vi.fn().mockResolvedValue(undefined),
}))

import { useAIStore } from './aiStore'
import type { AIMessage } from '../types/ai'

function msg(id: string, role: AIMessage['role'], content: string): AIMessage {
  return { id, role, content } as AIMessage
}

function lastPayload() {
  expect(mockSaveAISessionChanges).toHaveBeenCalled()
  const calls = mockSaveAISessionChanges.mock.calls
  return calls[calls.length - 1][0] as {
    sessions: Array<{ id: string; name: string; messages: Array<{ id: string }> }>
    currentSessionId: string
  }
}

describe('AI message deletion is persisted (security.md FE-Medium)', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
  })

  it('deleteMessage stays deleted after switching away and back', async () => {
    const ai = useAIStore()
    ai.createSession()
    const first = ai.currentSessionId!
    ai.addMessage(msg('m1', 'user', 'hello'))
    ai.addMessage(msg('m2', 'assistant', 'world'))
    expect(await ai.flushForQuit()).toBe('ok')

    ai.deleteMessage('m2')
    expect(ai.messages.map(m => m.id)).toEqual(['m1'])

    // View and session array must both lose m2: switchSession rebuilds the
    // view from s.messages, so a view-only splice resurrects the message.
    ai.createSession()
    ai.switchSession(first)
    expect(ai.messages.map(m => m.id)).toEqual(['m1'])

    // And the persisted payload must not contain it either.
    expect(await ai.flushForQuit()).toBe('ok')
    const persisted = lastPayload().sessions.find(s => s.id === first)
    expect(persisted?.messages.map(m => m.id)).toEqual(['m1'])
  })

  it('truncateFrom keeps everything after the cut point gone after a round-trip', async () => {
    const ai = useAIStore()
    ai.createSession()
    const first = ai.currentSessionId!
    ai.addMessage(msg('m1', 'user', 'a'))
    ai.addMessage(msg('m2', 'assistant', 'b'))
    ai.addMessage(msg('m3', 'user', 'c'))

    ai.truncateFrom('m2')
    expect(ai.messages.map(m => m.id)).toEqual(['m1'])

    // createSession derives its id from Date.now(); tick before creating the
    // second session or both get one id.
    await new Promise((r) => setTimeout(r, 1))
    ai.createSession()
    ai.switchSession(first)
    expect(ai.messages.map(m => m.id)).toEqual(['m1'])

    expect(await ai.flushForQuit()).toBe('ok')
    const persisted = lastPayload().sessions.find(s => s.id === first)
    expect(persisted?.messages.map(m => m.id)).toEqual(['m1'])
  })
})

describe('incremental persistence only ships changed sessions', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
  })

  it('omits clean sessions from the payload', async () => {
    const ai = useAIStore()
    ai.createSession()
    const clean = ai.currentSessionId!
    ai.addMessage(msg('c1', 'user', 'clean session message'))
    expect(await ai.flushForQuit()).toBe('ok')
    expect(lastPayload().sessions.find(s => s.id === clean)?.messages.map(m => m.id)).toEqual(['c1'])

    ai.createSession()
    const dirty = ai.currentSessionId!
    ai.addMessage(msg('d1', 'user', 'dirty session message'))
    await ai.doSave(dirty)

    const save2 = lastPayload()
    expect(save2.sessions.find(s => s.id === clean)).toBeUndefined()
    expect(save2.sessions.find(s => s.id === dirty)?.messages.map(m => m.id)).toEqual(['d1'])
  })

  it('renaming a non-current session marks that session dirty', async () => {
    const ai = useAIStore()
    ai.createSession()
    const a = ai.currentSessionId!
    ai.addMessage(msg('a1', 'user', 'a'))
    expect(await ai.flushForQuit()).toBe('ok')

    ai.createSession()
    ai.renameSession(a, 'renamed')
    await ai.doSave(a)

    const after = lastPayload().sessions.find(s => s.id === a)
    expect(after?.name).toBe('renamed')
    expect(after?.messages.map(m => m.id)).toEqual(['a1'])
  })
})
