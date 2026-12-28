import { afterEach, describe, expect, it, vi } from 'vitest'
import { CATALOG_STATE } from '@numen/core-client'
import { createLostConnection, createMockCatalogEntry } from '@numen/core-client/testing'
import { setPluginLocales } from '@numen/plugin-host'
import { createTranslator, getLanguage, setLanguage } from '@numen/ui'
import { createAnsweredApi, createAnsweredClients } from '@/testing/coreAnswers'
import { createCatalogReader } from './catalog'
import { createHealthApi } from './health'
import { createLogHost } from './logs'
import { createProcessHost } from './processes'

describe('the entries of the catalog', () => {
  it('arrive with the category, the feature and the kinds of tab of each plugin', async () => {
    const { listCatalog } = createAnsweredApi({
      pluginCatalog: {
        listCatalog: () => ({
          entries: [
            createMockCatalogEntry('notes', {
              category: 'Editors',
              feature: 'Markdown notes',
              tabKinds: ['note', { kind: 'reader:markdown', title: 'Markdown' }],
            }),
            {
              id: 'legacy',
              name: 'legacy',
              version: '1.0.0',
              description: '',
              category: 'Tools',
              contributes: { category: '', feature: '', tabKinds: [] },
              state: CATALOG_STATE.AVAILABLE,
            },
            {
              id: 'bare',
              name: 'bare',
              version: '1.0.0',
              description: '',
              category: '',
              state: CATALOG_STATE.DISABLED,
            },
          ],
        }),
      },
    }).plugins

    const answer = await listCatalog()

    expect(answer).toStrictEqual({
      ok: true,
      value: {
        entries: [
          {
            id: 'notes',
            name: 'notes',
            version: '1.0.0',
            description: '',
            category: 'Editors',
            feature: 'Markdown notes',
            tabKinds: ['note', 'reader:markdown'],
            isAvailable: false,
            auditStatus: null,
            provenance: null,
            revocations: [],
          },
          {
            id: 'legacy',
            name: 'legacy',
            version: '1.0.0',
            description: '',
            category: 'Tools',
            feature: '',
            tabKinds: [],
            isAvailable: true,
            auditStatus: null,
            provenance: null,
            revocations: [],
          },
          {
            id: 'bare',
            name: 'bare',
            version: '1.0.0',
            description: '',
            category: '',
            feature: '',
            tabKinds: [],
            isAvailable: false,
            auditStatus: null,
            provenance: null,
            revocations: [],
          },
        ],
        sourceFailures: [],
      },
    })
  })

  it('mark only an available entry as offered', async () => {
    const { listCatalog } = createAnsweredApi({
      pluginCatalog: {
        listCatalog: () => ({
          entries: [
            createMockCatalogEntry('a', { state: CATALOG_STATE.AVAILABLE }),
            createMockCatalogEntry('b', { state: CATALOG_STATE.DISABLED }),
          ],
        }),
      },
    }).plugins

    const answer = await listCatalog()

    expect(answer.ok && answer.value.entries.map((one) => one.isAvailable)).toStrictEqual([
      true,
      false,
    ])
  })

  it('carry the audit and the provenance of their version and the revoked versions of their plugin', async () => {
    const { listCatalog } = createAnsweredApi({
      pluginCatalog: {
        listCatalog: () => ({
          entries: [
            createMockCatalogEntry('org.example.pdf', {
              category: 'Readers',
              auditStatus: 'warn',
              provenance: {
                commit: '4f0c2a9',
                commitUrl: 'https://example.org/commit/4f0c2a9',
                runUrl: '',
              },
            }),
            createMockCatalogEntry('org.example.notes'),
          ],
          revocations: [
            { id: 'org.example.pdf', version: '1.0.0', reason: 'Sends opened books away' },
            { id: 'org.example.pdf', version: '*', reason: 'Withdrawn by the author' },
            { id: 'org.example.clipper', version: '*', reason: 'Withdrawn by the author' },
          ],
        }),
      },
    }).plugins

    const answer = await listCatalog()

    if (!answer.ok) throw new Error(answer.error)
    const [pdf, notes] = answer.value.entries
    expect(pdf?.auditStatus).toBe('warn')
    expect(pdf?.provenance).toStrictEqual({
      commit: '4f0c2a9',
      commitUrl: 'https://example.org/commit/4f0c2a9',
      runUrl: null,
    })
    expect(pdf?.revocations).toStrictEqual([
      { version: '1.0.0', reason: 'Sends opened books away' },
      { version: '*', reason: 'Withdrawn by the author' },
    ])
    expect(notes?.auditStatus).toBeNull()
    expect(notes?.provenance).toBeNull()
    expect(notes?.revocations).toStrictEqual([])
  })

  it('name the sources that could not be read', async () => {
    const { listCatalog } = createAnsweredApi({
      pluginCatalog: {
        listCatalog: () => ({
          entries: [],
          sourceErrors: [{ source: 'sample-index', message: 'timed out' }],
        }),
      },
    }).plugins

    const answer = await listCatalog()

    expect(answer.ok && answer.value.sourceFailures).toStrictEqual([
      { source: 'sample-index', message: 'timed out' },
    ])
  })

  it('answer why the catalog cannot be read, or when it lists nothing', async () => {
    const { listCatalog } = createAnsweredApi({
      pluginCatalog: {
        listCatalog: () => {
          throw createLostConnection('gone')
        },
      },
    }).plugins

    expect(await listCatalog()).toStrictEqual({
      ok: false,
      error: 'Numen is not responding; retrying',
    })

    const readEmpty = createCatalogReader({
      list: () =>
        Promise.resolve({
          ok: false,
          error: { error: 'notFound', message: 'not found', sourceErrors: [] },
        }),
    } as never)
    expect(await readEmpty()).toStrictEqual({ ok: false, error: 'it lists nothing' })
  })
})

describe('createHealthApi and createProcessHost', () => {
  afterEach(() => {
    setLanguage('en')
    setPluginLocales([], { createTranslator, getLanguage })
  })

  it('reports and clears plugin health items', async () => {
    const reported: object[] = []
    const cleared: object[] = []
    const health = createHealthApi(
      createAnsweredClients({
        pluginHealth: {
          reportHealth: (req) => {
            reported.push(req)
            return {}
          },
          clearHealth: (req) => {
            cleared.push(req)
            return {}
          },
        },
      }).pluginHealth,
    )

    await health.healthReports.reportHealth('org.example.atlas', {
      key: 'quota',
      severity: 'warning',
      text: 'Half used',
    })
    await health.healthReports.clearHealth('org.example.atlas', 'quota')

    expect(reported).toMatchObject([
      { item: { pluginId: 'org.example.atlas', key: 'quota', text: 'Half used' } },
    ])
    expect(cleared).toMatchObject([{ pluginId: 'org.example.atlas', key: 'quota' }])
  })

  it('watches running plugin processes until disposed', async () => {
    const host = createProcessHost(
      createAnsweredClients({
        pluginProcessService: {
          watchPluginProcesses: async function* () {
            yield { processes: [], timeUnixMs: 42n }
          },
        },
      }).pluginProcessService,
    )
    const seen: number[] = []
    const subscription = host.watch((_processes, time) => {
      seen.push(time)
      subscription.dispose()
    })

    await vi.waitFor(() => expect(seen).toStrictEqual([42]))
  })

  it('gives the health text of a process in the current language', async () => {
    const pluginId = 'org.example.atlas'
    setPluginLocales(
      [
        {
          id: pluginId,
          locales: {
            en: '{"health.tiles": "The tiles of {region} are old"}',
            ru: '{"health.tiles": "Плитки устарели: {region}"}',
          },
        },
      ],
      { createTranslator, getLanguage },
    )
    setLanguage('ru')
    const host = createProcessHost(
      createAnsweredClients({
        pluginProcessService: {
          watchPluginProcesses: async function* () {
            yield {
              processes: [
                { pluginId, healthText: 'health.tiles', params: { region: 'Alps' } },
                { pluginId, healthText: 'open tiles: no such file' },
              ],
            }
          },
        },
      }).pluginProcessService,
    )
    const seen: string[][] = []
    const subscription = host.watch((processes) => {
      seen.push(processes.map((one) => one.healthText))
      subscription.dispose()
    })

    await vi.waitFor(() =>
      expect(seen).toStrictEqual([['Плитки устарели: Alps', 'open tiles: no such file']]),
    )
  })

  it('sends the running plugins again in the new language when it changes', async () => {
    const pluginId = 'org.example.atlas'
    setPluginLocales(
      [
        {
          id: pluginId,
          locales: {
            en: '{"health.tiles": "The tiles are old"}',
            ru: '{"health.tiles": "Плитки устарели"}',
          },
        },
      ],
      { createTranslator, getLanguage },
    )
    const host = createProcessHost(
      createAnsweredClients({
        pluginProcessService: {
          watchPluginProcesses: async function* () {
            yield { processes: [{ pluginId, healthText: 'health.tiles' }] }
          },
        },
      }).pluginProcessService,
    )
    const seen: string[] = []
    const subscription = host.watch((processes) => {
      seen.push(...processes.map((one) => one.healthText))
    })
    await vi.waitFor(() => expect(seen).toContain('The tiles are old'))

    setLanguage('ru')

    await vi.waitFor(() => expect(seen.at(-1)).toBe('Плитки устарели'))
    subscription.dispose()
  })

  it('returns a lease reason as a sentence with the name of the file', async () => {
    const pluginId = 'org.example.scans'
    setPluginLocales(
      [
        {
          id: pluginId,
          locales: {
            en: '{"task.read": "Reading {file}"}',
            ru: '{"task.read": "Чтение {file}"}',
          },
        },
      ],
      { createTranslator, getLanguage },
    )
    setLanguage('ru')
    const host = createProcessHost(
      createAnsweredClients({
        pluginProcessService: {
          watchPluginProcesses: async function* () {
            yield {
              processes: [
                {
                  pluginId,
                  holders: [
                    { requester: 'Search', reason: 'find places' },
                    { requester: 'Scans', reason: 'task.read', params: { file: 'mill.pdf' } },
                  ],
                },
              ],
            }
          },
        },
      }).pluginProcessService,
    )
    const seen: string[][] = []
    const subscription = host.watch((processes) => {
      seen.push(processes.flatMap(({ holders }) => holders.map((one) => one.reason)))
      subscription.dispose()
    })

    await vi.waitFor(() => expect(seen).toStrictEqual([['find places', 'Чтение mill.pdf']]))
  })

  it('watches and writes structured logs for a plugin', async () => {
    const written: object[] = []
    const getLogs = createLogHost(
      createAnsweredClients({
        logService: {
          watchLogs: async function* () {
            yield {
              entries: [
                {
                  timeUnixMs: 100n,
                  level: 2,
                  source: 'core',
                  message: 'started',
                  propertiesJson: { ok: 'true' },
                },
              ],
            }
          },
          writeLog: (req) => {
            written.push(req)
            return {}
          },
        },
      }).logService,
    )
    const host = getLogs('md.numen.tools.logs')
    const seen: string[] = []
    const subscription = host.watch((entries) => {
      seen.push(...entries.map((one) => one.message))
      subscription.dispose()
    })

    await vi.waitFor(() => expect(seen).toStrictEqual(['started']))
    await host.write({ level: 'debug', message: 'opened tab', properties: { tab: 'logs' } })
    expect(written).toMatchObject([
      {
        level: 1,
        source: 'md.numen.tools.logs',
        message: 'opened tab',
        propertiesJson: { tab: '"logs"' },
      },
    ])
  })
})
