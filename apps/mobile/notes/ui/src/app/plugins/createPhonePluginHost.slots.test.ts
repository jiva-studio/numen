/**
 * Two plugin frontends on the phone through the real loader and host: one places a view in a slot of the other, and
 * calls its own backend. Only the files of the page package and the fetch of the wire, the edge where the core
 * answers, are stood in for.
 */
import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { mount } from '@vue/test-utils'
import { createCoreTransport } from '@numen/core-client/testing'
import { createApi, type HostServices, type PluginContext, type SlotItem } from '@numen/plugin-sdk'
import { setWire } from '@numen/plugin-sdk/wire'
import { createRelations } from '@numen/plugin-host'
import { createNoteApi, createPhoneVaultNotes } from '@/entities/note'
import { createMobileClients } from '@/shared/api/clients'
import { createPhonePluginHost } from './createPhonePluginHost'
import { createPhoneWorkspace } from './createPhoneWorkspace'
import { startPhonePlugins } from './startPhonePlugins'

const PLEX = 'org.example.plex'
const TAGS = 'org.example.tags'
const NODE_BELOW = 'plexGraph.nodeBelow'

const MANIFESTS: Readonly<Record<string, object>> = {
  [PLEX]: {
    id: PLEX,
    name: 'Plex',
    version: '1.0.0',
    protocol: 1,
    targets: ['mobile.notes'],
    frontend: {},
  },
  [TAGS]: {
    id: TAGS,
    name: 'Tags',
    version: '1.0.0',
    protocol: 1,
    targets: ['mobile.notes'],
    services: [TAGS],
    contributes: { slots: [{ slot: NODE_BELOW, view: 'plex-tags', title: 'Tags', order: 20 }] },
    frontend: {},
  },
}

interface Sent {
  readonly url: string
  readonly authorization: string | null
}

const TagChips = defineComponent({ setup: () => () => h('span', 'travel') })

async function startTwoPlugins() {
  const sent: Sent[] = []
  const below: (readonly SlotItem[])[] = []
  const answers: unknown[] = []
  const errors: unknown[] = []
  const answerTags = (async (url: RequestInfo | URL, init?: RequestInit) => {
    sent.push({ url: String(url), authorization: new Headers(init?.headers).get('Authorization') })
    return Response.json({ tags: { 'Lisbon.md': ['travel'] } })
  }) as typeof fetch
  const modules: Readonly<Record<string, object>> = {
    [PLEX]: {
      activate: (_plugin: PluginContext, host: HostServices) => {
        host.ui.slots.watchEntries(NODE_BELOW, (entries) => below.push(entries))
      },
    },
    [TAGS]: {
      activate: async (plugin: PluginContext) => {
        plugin.register.addSlotView({ id: 'plex-tags', component: TagChips })
        const answer = await createApi(TAGS).call('GetTagMap', {})
        answers.push(answer)
      },
    },
  }
  const clients = createMobileClients(createCoreTransport({}))
  const phone = createPhonePluginHost({
    workspace: createPhoneWorkspace({
      lastPath: ref('Lisbon.md'),
      readOpeningPath: async () => 'Lisbon.md',
      open: () => undefined,
      select: () => undefined,
      showError: (text) => errors.push(text),
    }),
    notes: createPhoneVaultNotes(clients.notes, createNoteApi(clients.notes)),
    relations: createRelations(clients.notes, async () => []),
    wire: { origin: 'http://127.0.0.1:41000', token: 'phone-token', fetch: answerTags },
    onError: (_pluginId, error) => errors.push(error),
  })
  const findId = (url: string) => [PLEX, TAGS].find((id) => url.includes(`/${id}/`)) ?? ''
  await startPhonePlugins(phone, [PLEX, TAGS], {
    fetch: (async (input: RequestInfo | URL) => {
      const url = String(input)
      return new Response(
        url.endsWith('manifest.json') ? JSON.stringify(MANIFESTS[findId(url)]) : '',
      )
    }) as typeof fetch,
    importModule: async (url) => modules[findId(url)] ?? {},
  })
  return { sent, below, answers, errors }
}

afterEach(() => {
  setWire(null)
})

describe('the plugins on the phone', () => {
  it('draws the view one plugin places in a slot of another', async () => {
    const { below, errors } = await startTwoPlugins()

    expect(errors).toStrictEqual([])
    const [entry] = below.at(-1) ?? []
    expect(entry).toMatchObject({ kind: 'view', pluginId: TAGS, view: 'plex-tags' })
    expect(entry?.kind === 'view' && mount(entry.component).text()).toBe('travel')
  })

  it('sends the calls of a plugin to its backend on the core of the phone, with the token of the core', async () => {
    const { sent, answers } = await startTwoPlugins()

    expect(sent).toStrictEqual([
      {
        url: `http://127.0.0.1:41000/${TAGS}/GetTagMap`,
        authorization: 'Bearer phone-token',
      },
    ])
    expect(answers).toStrictEqual([{ ok: true, value: { tags: { 'Lisbon.md': ['travel'] } } }])
  })
})
