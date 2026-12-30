/** Links by the identifier of a note in an answer on the card and in the chat, over the real note client. */
import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createCoreTransport } from '@numen/core-client/testing'
import { AnswerCard, FloatingBar } from '@numen/mobile-ui'
import { asValue } from '@numen/result'
import { createNoteApi } from '@/entities/note'
import { createMobileClients } from '@/shared/api/clients'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { NO_PLUGINS, agent, createStoryPhone } from '@/testing/home'
import HomeScreen from './HomeScreen.vue'

const DECISIONS = 'Projects/Atlas decisions.md'
const FOUND = 'note://01DECISIONS'
const MISSING = 'note://01GONE'
const ANSWER = `See [[${FOUND}]], [[${FOUND}|the reasons]] and [[${MISSING}]]`

async function askAgent() {
  const phone = createStoryPhone()
  const transport = createCoreTransport({
    notes: {
      resolveAddresses: () => ({
        links: [FOUND, MISSING].map((address) => ({
          raw: `[[${address}]]`,
          address,
          text: address,
        })),
        resolvedAddresses: [{ address: FOUND, path: DECISIONS }],
      }),
    },
  })
  const { findNotePaths } = createNoteApi(createMobileClients(transport).notes)
  const home = mount(HomeScreen, {
    attachTo: document.body,
    props: {
      vault: phone.getVault(),
      notes: { ...phone.notes, findNotePaths },
      files: phone.files,
      menu: {
        vaults: phone.vaults,
        health: phone.health,
        usage: phone.usage,
        subscription: phone.subscription,
        sync: phone.sync,
      },
      identity: phone.identity,
      watchVault: phone.watch,
      syncStatus: phone.syncStatus,
      agent: { ...agent, ask: () => Promise.resolve(asValue({ text: ANSWER })) },
      plugins: NO_PLUGINS,
      device: {
        timer: { start: () => 0, stop: () => undefined },
        keyboard: { getInset: () => 0, watch: () => () => undefined },
        storage: createMemoryStorage(),
      },
    },
    slots: { plex: '<p>the plex</p>' },
  })
  await flushPromises()
  home.getComponent(FloatingBar).vm.$emit('send', 'Where are the reasons?')
  await flushPromises()
  return home
}

afterEach(() => {
  document.body.innerHTML = ''
})

describe('a link by the identifier of a note', () => {
  it.each([
    { place: 'the card', root: '.home-foot', isChatOpen: false },
    { place: 'the chat', root: '.chat-page', isChatOpen: true },
  ])('shows the title and opens the note on $place', async ({ root, isChatOpen }) => {
    const home = await askAgent()
    if (isChatOpen) {
      home.getComponent(AnswerCard).vm.$emit('open')
      await flushPromises()
    }
    const links = home.get(root).findAll('a')

    expect(links.map((link) => link.text())).toEqual(['Atlas decisions', 'the reasons', MISSING])
    expect(links.map((link) => link.attributes('data-reaches'))).toEqual([
      undefined,
      undefined,
      'nothing',
    ])
    await links[0]?.trigger('click')
    await flushPromises()
    expect(home.emitted('focus')?.at(-1)).toEqual([DECISIONS])
  })
})
