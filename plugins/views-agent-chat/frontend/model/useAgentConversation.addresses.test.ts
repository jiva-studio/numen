/**
 * The notes an answer names: when the core is queried for a turn's wikilinks, and which turns are
 * redrawn as the answers arrive.
 */
import { describe, expect, it } from 'vitest'
import { nextTick, ref } from 'vue'
import type { Conversation } from '../thread'
import type { AgentTabDeps, ChatTarget, Turn } from '../types'
import { useAgentConversation } from './useAgentConversation'
import type { TextRange } from '@numen/plugin-sdk'
import { createLinkResolver } from '../fixtures/links'

const turn = (id: string, text: string): Turn => ({ id, text, voice: 'response', state: 'settled' })

const open = (
  turn: Turn[] = [],
  notes: Record<string, string> = {},
  chat: Pick<AgentTabDeps, 'openChat' | 'reportChatError'> = {},
) => {
  const turns = ref<Turn[]>(turn)
  const conversation: Conversation = {
    turns,
    isAnswerPending: ref(false),
    ask: async () => undefined,
    getSourcePath: () => null,
    stop: () => undefined,
  }
  const requests: string[] = []
  const openedCalls: [string, readonly TextRange[]][] = []
  const adjacentItems: string[] = []
  const resolveLinks = createLinkResolver(notes)
  const state = useAgentConversation(conversation, {
    ...chat,
    openFile: () => undefined,
    openFileAt: (path, ...spans) => openedCalls.push([path, spans]),
    openFileAdjacent: (path) => adjacentItems.push(path),
    resolveLinks: (text) => {
      requests.push(text)
      return resolveLinks(text)
    },
    openSettings: () => undefined,
  })
  return { state, turns, requests, opened: openedCalls, adjacentItems }
}

const settle = async () => {
  for (let step = 0; step < 6; step++) await nextTick()
}

const rewrite = (one: Turn, text: string) => {
  ;(one as { text: string }).text = text
}

const createPress = () => {
  let prevented = false
  const press = { preventDefault: () => (prevented = true) } as unknown as MouseEvent
  return { press, was: () => prevented }
}

describe('the notes an answer names', () => {
  it('requests the links of existing turns on creation', () => {
    const one = open([turn('a', 'See [[Entropy]].')])

    expect(one.requests).toEqual(['See [[Entropy]].'])
  })

  it('requests the links once per turn text', async () => {
    const one = open([turn('a', 'See [[Entropy]].')])
    one.turns.value = [...one.turns.value, turn('b', 'And [[Entropy]] with [[Order]].')]
    await settle()
    expect(one.state.addresses.turns.value).toHaveLength(2)
    expect(one.requests).toEqual(['See [[Entropy]].', 'And [[Entropy]] with [[Order]].'])
  })

  it('skips the request for a text without brackets', async () => {
    const one = open([turn('a', 'Nothing named here.')])
    await settle()

    expect(one.requests).toEqual([])
  })

  it('requests the links again when the last turn grows', async () => {
    const one = open([turn('a', 'See [[Entropy]].')])
    await settle()

    rewrite(one.turns.value[0]!, 'See [[Entropy]] and [[Order]].')
    await settle()

    expect(one.requests).toEqual(['See [[Entropy]].', 'See [[Entropy]] and [[Order]].'])
  })

  it('requests the latest text after the pending request completes', async () => {
    const one = open([turn('a', 'See [[Entropy]].')])

    rewrite(one.turns.value[0]!, 'See [[Order]].')
    one.turns.value = [...one.turns.value]
    await settle()

    expect(one.requests).toEqual(['See [[Entropy]].', 'See [[Order]].'])
    expect(one.state.addresses.turns.value[0]?.unresolved).toEqual(['name://Order'])
  })
})

describe('a turn drawn with the notes that reach nothing', () => {
  it('is the turn itself where it names no note', async () => {
    const one = open([turn('a', 'See nothing.')])
    await settle()

    expect(one.state.addresses.turns.value[0]).toBe(one.turns.value[0])
  })

  it('carries the links the core read, and no address where every note was found', async () => {
    const one = open([turn('a', 'See [[Entropy|heat]].')], { 'name://Entropy': 'Entropy.md' })
    await settle()

    expect(one.state.addresses.turns.value[0]?.links).toEqual([
      { raw: '[[Entropy|heat]]', href: 'name://Entropy', text: 'heat' },
    ])
    expect(one.state.addresses.turns.value[0]?.unresolved).toEqual([])
  })

  it('is the same turn while nothing about its links changed', async () => {
    const one = open([turn('a', 'See [[Entropy]].')])
    await settle()

    const before = one.state.addresses.turns.value[0]

    one.turns.value = [...one.turns.value, turn('b', 'Plain.')]
    await settle()

    expect(one.state.addresses.turns.value[0]).toBe(before)
  })

  it('keeps the previous links while the longer text resolves', async () => {
    const one = open([turn('a', 'See [[Entropy]].')])
    await settle()

    one.turns.value = [turn('a', 'See [[Entropy]] and more')]

    expect(one.state.addresses.turns.value[0]?.links?.map((link) => link.raw)).toEqual([
      '[[Entropy]]',
    ])
  })

  it('names the notes again once they change while the turn stays', async () => {
    const one = open([turn('a', 'See [[Entropy]].')])
    await settle()
    const before = one.state.addresses.turns.value[0]
    expect(before?.unresolved).toEqual(['name://Entropy'])

    rewrite(one.turns.value[0]!, 'See [[Entropy]] and [[Order]].')
    await settle()

    expect(one.state.addresses.turns.value[0]).not.toBe(before)
    expect(one.state.addresses.turns.value[0]?.unresolved).toEqual([
      'name://Entropy',
      'name://Order',
    ])
  })

  it('names the notes again when as many are named but not the same', async () => {
    const one = open([turn('a', 'See [[Entropy]] and [[Order]].')])
    await settle()
    expect(one.state.addresses.turns.value[0]?.unresolved).toEqual([
      'name://Entropy',
      'name://Order',
    ])

    rewrite(one.turns.value[0]!, 'See [[Entropy]] and [[Chaos]].')
    await settle()

    expect(one.state.addresses.turns.value[0]?.unresolved).toEqual([
      'name://Entropy',
      'name://Chaos',
    ])
  })
})

describe('a link inside an answer', () => {
  it('routes chat and message links before file resolution', () => {
    const targets: ChatTarget[] = []
    const one = open([], {}, { openChat: (target) => targets.push(target) })
    const chatId = 'a0bc98ef-5049-4a38-8ce4-67c774afa801'
    const messageId = 'ad202bda-c58c-4fbb-b70f-0612fdcfeb93'
    const press = createPress()
    const href = `numen://chat/${chatId}`
    one.state.addresses.followLink(turn('a', ''), href, press.press)
    one.state.addresses.followLink(turn('a', ''), `${href}/${messageId}`, press.press)
    expect(press.was()).toBe(true)
    expect(targets).toMatchObject([{ chatId }, { chatId, messageId }])
    expect(one.opened).toEqual([])
    expect(one.adjacentItems).toEqual([])
    expect(one.requests).toEqual([])
  })

  it('reports a malformed chat link, also one that names a passage, without opening a file', () => {
    const errors: string[] = []
    const one = open([], {}, { reportChatError: (message) => errors.push(message) })
    const press = createPress()
    const href = 'numen://chat/missing?start=1&length=4'
    one.state.addresses.followLink(turn('a', ''), href, press.press)
    expect(press.was()).toBe(true)
    expect(errors).toHaveLength(1)
    expect(one.opened).toEqual([])
    expect(one.adjacentItems).toEqual([])
  })

  it('is left to the browser when it names a web address', () => {
    const one = open()
    const press = createPress()
    const href = 'https://example.com'

    one.state.addresses.followLink(turn('a', `read ${href}`), href, press.press)

    expect(press.was()).toBe(false)
    expect(one.opened).toEqual([])
  })

  it('lights only the places of the file it names', () => {
    const one = open()
    const press = createPress()
    const text =
      '[a](numen:Source.pdf?start=10&length=4) [b](numen:Other.pdf?start=5&length=2) [c](numen:Source.pdf?start=90&length=2)'

    one.state.addresses.followLink(
      turn('a', text),
      'numen:Source.pdf?start=10&length=4',
      press.press,
    )

    expect(press.was()).toBe(true)
    expect(one.opened).toEqual([
      [
        'Source.pdf',
        [
          { start: 10, end: 14 },
          { start: 90, end: 92 },
        ],
      ],
    ])
  })

  it('opens the target note of a wikilink in the adjacent pane', async () => {
    const one = open([turn('a', 'See [[Entropy]].')], { 'name://Entropy': 'Entropy.md' })
    await settle()

    one.state.addresses.followLink(one.turns.value[0]!, 'name://Entropy', createPress().press)

    expect(one.adjacentItems).toEqual(['Entropy.md'])
  })

  it('opens no note for an address the core reached no note for', async () => {
    const one = open([turn('a', 'See [[Nowhere]].')])
    await settle()
    const press = createPress()

    one.state.addresses.followLink(one.turns.value[0]!, 'name://Nowhere', press.press)

    expect(one.adjacentItems).toEqual([])
    expect(press.was()).toBe(false)
  })

  it('prevents default browser navigation and opens relative or spanless numen note links', async () => {
    const one = open([turn('a', 'See [Amazon river](Amazon%20river.md).')], {
      'name://Amazon river': 'notes/Amazon river.md',
    })
    const press1 = createPress()
    one.state.addresses.followLink(one.turns.value[0]!, 'Amazon%20river.md', press1.press)
    expect(press1.was()).toBe(true)
    await settle()
    expect(one.adjacentItems).toEqual(['notes/Amazon river.md'])

    const press2 = createPress()
    one.state.addresses.followLink(one.turns.value[0]!, 'numen:notes%2FDirect.md', press2.press)
    expect(press2.was()).toBe(true)
    await settle()
    expect(one.adjacentItems).toEqual(['notes/Amazon river.md', 'notes/Direct.md'])
  })
})
