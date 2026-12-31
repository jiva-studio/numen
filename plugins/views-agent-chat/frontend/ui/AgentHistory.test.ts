import { mount } from '@vue/test-utils'
import { effectScope } from 'vue'
import { describe, expect, it, onTestFinished, vi } from 'vitest'
import { asValue } from '@numen/plugin-sdk'
import { chathistorytest } from '@numen/plugin-sdk/contracts/testing'
import { createAgentConnections, createHost } from '../fixtures'
import { createAgentKind } from '../model/kind'
import { useAgentConversation } from '../model/useAgentConversation'
import { useConversation } from '../thread'
import { t } from '../lib/t'
import type { ChatHit, ChatSearch } from '../types'
import AgentTab from './AgentTab.vue'

async function openSearch(otherTab = false) {
  vi.useFakeTimers()
  const scope = effectScope()
  const api = chathistorytest.createMemoryArchive()
  const connections = createAgentConnections({ frames: [] })
  const hits: ChatHit[] = []
  const search = vi.fn<ChatSearch>(async () => asValue(hits))
  const { kind } = createAgentKind(
    {
      ...createHost().host,
      history: {
        api,
        search,
        open: async () => (otherTab ? 'other' : 'source'),
        close: () => undefined,
      },
    },
    (deps) =>
      useAgentConversation(
        useConversation({
          connections: connections.host,
          conversation: 'source',
          paint: (draw) => draw(),
        }),
        deps,
      ),
    AgentTab,
  )
  const state = scope.run(() => kind.open!('', 'source'))!
  const chatId = otherTab ? crypto.randomUUID() : state.history!.chatId.value
  hits.push(
    { chatId, title: 'Wolves', excerpt: 'Wolves in spring', messageId: 'question' },
    { chatId, title: 'Wolves', excerpt: 'Wolves in winter', messageId: 'answer' },
  )
  await api.turns.beginTurn({
    chatId,
    runId: 'run',
    questionId: 'question',
    answerId: 'answer',
    text: 'Wolves in spring',
    parentId: '',
    agent: 'agent',
    model: 'model',
  })
  await api.turns.finishTurn({
    chatId,
    runId: 'run',
    sequence: 1,
    status: 'completed',
    text: 'Wolves in winter',
  })
  const wrapper = mount(AgentTab, { props: { state }, attachTo: document.body })
  onTestFinished(() => {
    wrapper.unmount()
    scope.stop()
    vi.useRealTimers()
  })
  await wrapper.get('button[aria-label="' + t('history.searchChats') + '"]').trigger('click')
  await wrapper.get('input[role="searchbox"]').setValue(' Wolves ')
  await vi.advanceTimersByTimeAsync(250)
  return { wrapper, search, hits, show: () => kind.onShow!(state, 'source') }
}

describe('returning to chat search', () => {
  it('returns from the selected message to the same query, row and scroll position', async () => {
    const { wrapper, show } = await openSearch()
    const row = wrapper.findAll('.agent-history__row')[1]!
    wrapper.get('.agent__welcome').element.scrollTop = 60
    await row.trigger('click')
    show()
    await vi.advanceTimersByTimeAsync(0)
    const message = wrapper.get('[data-message-id="answer"]')
    expect(document.activeElement).toBe(message.element)
    await message.trigger('keydown', { key: 'Escape' })
    await vi.advanceTimersByTimeAsync(250)
    expect(wrapper.get<HTMLInputElement>('input[role="searchbox"]').element.value).toBe(' Wolves ')
    expect(wrapper.get('.agent__welcome').element.scrollTop).toBe(60)
    expect(document.activeElement).toBe(wrapper.findAll('.agent-history__row')[1]!.element)
  })

  it('searches again on return and focuses the query when the source has gone', async () => {
    const { wrapper, search } = await openSearch()
    await wrapper.get('.agent-history__row').trigger('click')
    await vi.advanceTimersByTimeAsync(0)
    search.mockResolvedValueOnce(asValue([]))
    await wrapper.get('[data-message-id="question"]').trigger('keydown', { key: 'Escape' })
    await vi.advanceTimersByTimeAsync(250)
    expect(search).toHaveBeenLastCalledWith('Wolves')
    expect(wrapper.findAll('.agent-history__row')).toHaveLength(0)
    expect(document.activeElement).toBe(wrapper.get('input[role="searchbox"]').element)
  })

  it('follows the message identity when another tab was opened and the order changed', async () => {
    const { wrapper, hits, show } = await openSearch(true)
    await wrapper.findAll('.agent-history__row')[1]!.trigger('click')
    await vi.advanceTimersByTimeAsync(0)
    hits.reverse()
    show()
    await vi.advanceTimersByTimeAsync(250)
    const first = wrapper.get('.agent-history__row')
    expect(first.text()).toContain('winter')
    expect(document.activeElement).toBe(first.element)
  })
})
