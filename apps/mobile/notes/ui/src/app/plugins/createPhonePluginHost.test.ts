/**
 * A plugin frontend started on the phone: the real loader and host, the notes of the vault read through the real note
 * client from a NoteService held in memory. Only the files of the page package are stood in for: the manifest the
 * loader fetches and the module it imports.
 */
import { describe, expect, it } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { flushPromises } from '@vue/test-utils'
import { NOTE_RELATION } from '@numen/core-client'
import { createCoreTransport } from '@numen/core-client/testing'
import {
  createRelations,
  type HostServices,
  type NoteGraph,
  type PluginContext,
  type VaultChangeEvent,
} from '@numen/plugin-host'
import { asFailure } from '@numen/result'
import { createPhoneVaultAttachments } from '@/entities/file'
import { createNoteApi, createPhoneVaultNotes } from '@/entities/note'
import { createPluginSettingsApi, createPluginSettingValues } from '@/entities/plugin-settings'
import { createNoteCommands } from '@/features/note-create'
import { createMobileClients, createSettingsClients } from '@/shared/api/clients'
import { createPhonePluginHost } from './createPhonePluginHost'
import { createPluginTabServices } from '@/features/plugin-tab'
import { createPhoneWorkspace } from './createPhoneWorkspace'
import { startPhonePlugins } from './startPhonePlugins'
import { startShippedPlugins } from './startShippedPlugins'

const PLEX_PLUGIN = 'org.example.plex'

const MANIFEST = {
  id: PLEX_PLUGIN,
  name: 'Plex',
  version: '1.0.0',
  protocol: 1,
  targets: ['mobile.notes'],
  permissions: ['vault:read', 'vault:write'],
  contributes: { tabKinds: [{ kind: 'plex', title: 'Plex' }] },
  frontend: {},
}

/** What the plugin read from the phone on activation, and the vault changes it received. */
interface Seen {
  target?: string
  hasWorkspace?: boolean
  editor?: ReturnType<PluginContext['settings']['getEditor']>
  hasRelations?: boolean
  graphs?: readonly NoteGraph[]
  changes: VaultChangeEvent[]
  thickness: unknown[]
}

function createPlexModule(seen: Seen) {
  return {
    activate: async (plugin: PluginContext, host: HostServices) => {
      seen.target = plugin.identity.target
      seen.hasWorkspace = host.ui.workspace !== undefined
      seen.editor = plugin.settings.getEditor()
      seen.hasRelations = host.vault.relations !== undefined
      seen.graphs = await host.vault.notes?.listRelatedNotes(['Cooking.md'])
      seen.thickness.push(plugin.settings.get('lineThickness'))
      plugin.settings.onChange('lineThickness', (value) => {
        seen.thickness.push(value)
      })
      host.events.onVaultChange((event) => {
        seen.changes.push(event)
      })
      plugin.register.addTabKind({
        kind: 'plex',
        component: defineComponent({ setup: () => () => h('div') }),
        placement: { pane: 'main', order: 0 },
      })
      host.ui.workspace?.files.open('Bread.md')
    },
  }
}

const servePageFiles = (manifest: object) =>
  (async (input: RequestInfo | URL) => {
    const url = String(input instanceof Request ? input.url : input)
    return new Response(url.endsWith('manifest.json') ? JSON.stringify(manifest) : '')
  }) as typeof fetch

async function startPlex(
  createModule: (seen: Seen) => ReturnType<typeof createPlexModule> = createPlexModule,
  manifest: object = MANIFEST,
) {
  const transport = createCoreTransport({
    files: {
      listFiles: () => ({
        entries: [{ name: 'sea.png', path: 'sea.png', isAbsent: true }],
      }),
      readFileBytes: () => ({ content: new Uint8Array([1, 2, 3]) }),
      createFileBytes: () => ({}),
    },
    notes: {
      listRelatedNotes: (request) => ({
        graphs: request.paths.map((path) => ({
          focus: { path, title: path.replace(/\.md$/, '') },
          relatedNotes: [
            { note: { path: 'Bread.md', title: 'Bread' }, relation: NOTE_RELATION.CHILD },
          ],
        })),
      }),
    },
    settingsService: {
      getSettings: () => ({
        plugins: [
          {
            id: PLEX_PLUGIN,
            name: 'Plex',
            settings: [
              { key: 'lineThickness', type: 'range', title: 'Line thickness', valueJson: '3' },
            ],
          },
        ],
      }),
      writeSettings: () => ({}),
    },
  })
  const clients = createMobileClients(transport)
  const opened: string[] = []
  const errors: unknown[] = []
  const seen: Seen = { changes: [], thickness: [] }
  const asked = { newNotes: 0 }
  const settings = createPluginSettingValues(
    createPluginSettingsApi(createSettingsClients(transport)),
  )
  await settings.api.read()
  const phone = createPhonePluginHost({
    workspace: createPhoneWorkspace({
      lastPath: ref('Cooking.md'),
      readOpeningPath: async () => 'Cooking.md',
      open: (path) => opened.push(path),
      select: () => undefined,
      showError: (text) => errors.push(text),
    }),
    commands: createNoteCommands(() => {
      asked.newNotes += 1
    }),
    vault: {
      notes: createPhoneVaultNotes(clients.notes, createNoteApi(clients.notes), clients.search),
      attachments: createPhoneVaultAttachments(clients.files),
      relations: createRelations(clients.notes, async () => []),
    },
    tabs: createPluginTabServices(transport, () => ({
      id: 'garden',
      name: 'Garden',
    })),
    settings,
    wire: { origin: 'http://127.0.0.1:41000', token: 'phone-token' },
    onError: (_pluginId, error) => errors.push(error),
  })
  await startPhonePlugins(phone, [PLEX_PLUGIN], {
    fetch: servePageFiles(manifest),
    importModule: async () => createModule(seen),
  })
  return { phone, seen, opened, errors, settings, asked }
}

describe('a plugin frontend on the phone', () => {
  it('lists, reads and creates attachments through the phone host', async () => {
    const answers: unknown[] = []
    const { errors } = await startPlex(() => ({
      activate: async (_plugin, host) => {
        const files = host.vault.attachments
        answers.push(await files?.list(''))
        answers.push(await files?.readBytes('sea.png'))
        answers.push(await files?.createBytes('tree.png', new Uint8Array([0, 255])))
      },
    }))
    expect(errors).toStrictEqual([])
    expect(answers).toEqual([
      [expect.objectContaining({ path: 'sea.png', isAbsent: true })],
      { ok: true, value: new Uint8Array([1, 2, 3]) },
      { ok: true, value: 'tree.png' },
    ])
  })

  it('runs in the window of the phone, with its workspace, the notes of the vault and their relations', async () => {
    const { seen, errors } = await startPlex()

    expect(errors).toStrictEqual([])
    expect(seen.target).toBe('mobile.notes')
    expect(seen.hasWorkspace).toBe(true)
    expect(seen.hasRelations).toBe(true)
    expect(seen.graphs?.[0]?.focus.title).toBe('Cooking')
    expect(seen.graphs?.[0]?.related).toMatchObject([{ title: 'Bread', relation: 'child' }])
  })

  it('gets the setting that the text of a note wraps and has no line numbers', async () => {
    const { seen } = await startPlex()

    expect(seen.editor).toStrictEqual({ softWrap: true, lineNumbers: false })
  })

  it('registers the plex the phone draws', async () => {
    const { phone } = await startPlex()

    expect(phone.kinds.value.map((kind) => kind.kind)).toContain('plex')
  })

  it('opens the note the plugin asks to open', async () => {
    const { opened } = await startPlex()

    expect(opened).toStrictEqual(['Bread.md'])
  })

  it('delivers each vault change to the plugin', async () => {
    const { phone, seen } = await startPlex()

    phone.emitVaultChange({ paths: ['Soup.md'] })
    await flushPromises()

    expect(seen.changes).toStrictEqual([{ paths: ['Soup.md'] }])
  })

  it('gives the plugin the stored value of its setting and each value written after', async () => {
    const { seen, settings } = await startPlex()

    await settings.api.write(`${PLEX_PLUGIN}/lineThickness`, 4)
    await flushPromises()

    expect(seen.thickness).toStrictEqual([3, 4])
  })

  it('asks for the title of a new note when the plugin runs Create note, and answers no note made yet', async () => {
    let made: string | undefined
    const { asked, errors } = await startPlex(() => ({
      activate: async (_plugin: PluginContext, host: HostServices) => {
        made = await host.ui.commands?.run('app:note.create')
      },
    }))

    expect(errors).toStrictEqual([])
    expect(asked.newNotes).toBe(1)
    expect(made).toBe('')
  })

  it('drops the plex once the plugin is stopped', async () => {
    const { phone } = await startPlex()

    phone.host.disposePlugin(PLEX_PLUGIN)

    expect(phone.kinds.value.map((kind) => kind.kind)).not.toContain('plex')
  })

  it('is loading until its loading ended, and while a plugin starts again', async () => {
    const { phone } = await startPlex()
    expect(phone.loading.isLoading.value).toBe(true)

    phone.loading.end()
    expect(phone.loading.isLoading.value).toBe(false)

    phone.loading.status.state.starting.value = new Set([PLEX_PLUGIN])
    expect(phone.loading.isLoading.value).toBe(true)
  })

  it('ends the loading when the settings of the plugins cannot be read', async () => {
    const { phone, settings } = await startPlex()

    await startShippedPlugins(phone, {
      ...settings.api,
      read: async () => asFailure('the core is gone'),
    })

    expect(phone.loading.isLoading.value).toBe(false)
  })

  it('takes the plex away when its plugin is switched off, and is then not loading', async () => {
    const { phone, settings } = await startPlex()
    phone.loading.end()

    await settings.api.write(`${PLEX_PLUGIN}/enabled`, false)
    await flushPromises()

    expect(phone.kinds.value).toStrictEqual([])
    expect(phone.loading.isLoading.value).toBe(false)
    expect(phone.loading.tabFailure.value).toBe('')
  })

  it('says why the plugin of the plex did not start', async () => {
    const { phone } = await startPlex(() => ({
      activate: () => Promise.reject(new Error('the graph is broken')),
    }))

    expect(phone.kinds.value).toStrictEqual([])
    expect(phone.loading.tabFailure.value).toBe('The plugin stopped with an unexpected error')
  })

  it('does not give the failure of a plugin without a tab as the reason', async () => {
    const { phone } = await startPlex(
      () => ({ activate: () => Promise.reject(new Error('the tags are broken')) }),
      { ...MANIFEST, contributes: {} },
    )

    expect(phone.loading.tabFailure.value).toBe('')
  })

  it('keeps the reason of the notes apart from the reason of the plex', async () => {
    const { phone } = await startPlex(
      () => ({ activate: () => Promise.reject(new Error('the editor is broken')) }),
      { ...MANIFEST, contributes: { tabKinds: [{ kind: 'note', title: 'Note' }] } },
    )

    expect(phone.loading.noteFailure.value).toBe('The plugin stopped with an unexpected error')
    expect(phone.loading.tabFailure.value).toBe('')
  })

  it('drops only the kind the plugin takes back', async () => {
    const pane = defineComponent({ setup: () => () => h('div') })
    const placement = { pane: 'main', order: 0 } as const
    let plex: ReturnType<PluginContext['register']['addTabKind']> | undefined
    const { phone } = await startPlex(
      () => ({
        activate: async (plugin: PluginContext) => {
          plex = plugin.register.addTabKind({ kind: 'plex', component: pane, placement })
          plugin.register.addTabKind({ kind: 'outline', component: pane, placement })
        },
      }),
      {
        ...MANIFEST,
        contributes: {
          tabKinds: [
            { kind: 'plex', title: 'Plex' },
            { kind: 'outline', title: 'Outline' },
          ],
        },
      },
    )

    plex?.dispose()

    expect(phone.kinds.value.map((kind) => kind.kind)).toStrictEqual(['outline'])
  })
})
