/**
 * Two plugin frontends on the phone through the real loader and host: one places a view in a slot of the other. Only
 * the files of the page package are stood in for.
 */
import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { mount } from '@vue/test-utils'
import { createCoreTransport } from '@numen/core-client/testing'
import {
  createPluginHistory,
  createRelations,
  setWire,
  type HostServices,
  type PluginContext,
  type SlotItem,
} from '@numen/plugin-host'
import { asValue } from '@numen/result'
import { createNoteApi, createPhoneVaultNotes } from '@/entities/note'
import { createPluginSettingValues } from '@/entities/plugin-settings'
import { createNoteCommands } from '@/features/note-create'
import {
  createAgentClients,
  createMobileClients,
} from '@/shared/api/clients'
import { createPhonePluginHost } from './createPhonePluginHost'
import { createPhoneVaults } from './createPhoneVaults'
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
    contributes: { slots: [{ slot: NODE_BELOW, view: 'plex-tags', title: 'Tags', order: 20 }] },
    frontend: {},
  },
}

const TagChips = defineComponent({ setup: () => () => h('span', 'travel') })

async function startTwoPlugins() {
  const below: (readonly SlotItem[])[] = []
  const errors: unknown[] = []
  const modules: Readonly<Record<string, object>> = {
    [PLEX]: {
      activate: (_plugin: PluginContext, host: HostServices) => {
        host.ui.slots.watchEntries(NODE_BELOW, (entries) => below.push(entries))
      },
    },
    [TAGS]: {
      activate: (plugin: PluginContext) => {
        plugin.register.addSlotView({ id: 'plex-tags', component: TagChips })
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
    commands: createNoteCommands(() => undefined),
    notes: createPhoneVaultNotes(clients.notes, createNoteApi(clients.notes), clients.search),
    relations: createRelations(clients.notes, async () => []),
    history: createPluginHistory(createAgentClients(createCoreTransport({})).history),
    vaults: createPhoneVaults(() => ({ id: 'garden', name: 'Garden' })),
    openTab: () => undefined,
    settings: createPluginSettingValues({
      read: () => Promise.resolve(asValue([])),
      write: () => Promise.resolve(asValue(undefined)),
    }),
    wire: { origin: 'http://127.0.0.1:41000', token: 'phone-token' },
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
  return { below, errors }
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
})
