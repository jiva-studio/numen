/**
 * The draft of an agent tab and the file a line about work opens, tested without a screen.
 */
import { describe, expect, it } from 'vitest'
import { ref } from 'vue'
import type { Conversation } from '../thread'
import type { Turn } from '../types'
import { useAgentConversation } from './useAgentConversation'
import { createLinkResolver } from '../fixtures/links'

const createConversation = (paths: Record<string, string> = {}) => {
  const request: string[] = []
  const conversation: Conversation = {
    turns: ref<Turn[]>([]),
    isAnswerPending: ref(false),
    ask: async (text) => {
      request.push(text)
    },
    getSourcePath: (turn) => paths[turn] ?? null,
    stop: () => undefined,
  }
  return { conversation, requests: request }
}

const createTab = (paths: Record<string, string> = {}) => {
  const { conversation, requests } = createConversation(paths)
  const files: string[] = []
  const state = useAgentConversation(conversation, {
    openFile: (path) => files.push(path),
    openFileAt: () => undefined,
    openFileAdjacent: () => undefined,
    resolveLinks: createLinkResolver({}),
    openSettings: () => undefined,
  })
  return { state, files, requests }
}

const turn = (id: string, text: string): Turn => ({ id, text, voice: 'response', state: 'settled' })

describe('a question sent', () => {
  it('is empty currently open, which the window reports itself', () => {
    const one = createTab()

    one.state.draft.send('what is this about')

    expect(one.requests).toEqual(['what is this about'])
  })

  it('empties the composer, so the question is not sent twice', () => {
    const one = createTab()
    one.state.draft.setQuestion('half a question')

    one.state.draft.send('half a question')

    expect(one.state.draft.userQuestion.value).toBe('')
  })
})

describe('a line about work pressed', () => {
  it('opens the file that call worked on', () => {
    const one = createTab({ call: 'Source.pdf' })

    one.state.draft.openTurnSource(turn('call', 'read Source.pdf'))

    expect(one.files).toEqual(['Source.pdf'])
  })

  it('opens nothing for a line that names no file', () => {
    const one = createTab()

    one.state.draft.openTurnSource(turn('turn-1', 'a sentence'))

    expect(one.files).toEqual([])
  })
})
