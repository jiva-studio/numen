import { describe, expect, it, vi } from 'vitest'
import { CATALOG_STATE } from '@numen/core-client'
import { createLostConnection, createMockCatalogEntry } from '@numen/core-client/testing'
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
            audits: [],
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
            audits: [],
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
            audits: [],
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

  it('carry the code audits of their plugin and leave out an audit of an unknown result', async () => {
    const audit = {
      version: '2.0.0',
      commit: '4f0c2a9',
      auditedAt: '2026-12-05T10:00:00Z',
      status: 'warn',
      reviewer: 'Example Model',
      summary: 'Sends book titles to a server.',
      charsRead: 3000n,
      charsTotal: 4000n,
      findings: [
        {
          severity: 'warning',
          rule: 'network',
          file: 'backend/send.go',
          line: 12,
          message: 'Posts titles.',
          explanation: 'The address is fixed.',
        },
        {
          severity: 'unknown',
          rule: '',
          file: 'manifest.json',
          line: 0,
          message: 'Asks to read the vault.',
          explanation: '',
        },
      ],
    }
    const { listCatalog } = createAnsweredApi({
      pluginCatalog: {
        listCatalog: () => ({
          entries: [
            createMockCatalogEntry('org.example.pdf', {
              audits: [audit, { ...audit, version: '1.0.0', status: 'skipped', findings: [] }],
            }),
          ],
        }),
      },
    }).plugins

    const answer = await listCatalog()

    if (!answer.ok) throw new Error(answer.error)
    expect(answer.value.entries[0]?.audits).toStrictEqual([
      {
        version: '2.0.0',
        commit: '4f0c2a9',
        auditedAt: '2026-12-05T10:00:00Z',
        status: 'warn',
        reviewer: 'Example Model',
        summary: 'Sends book titles to a server.',
        charsRead: 3000,
        charsTotal: 4000,
        findings: [
          {
            severity: 'warning',
            rule: 'network',
            file: 'backend/send.go',
            line: 12,
            message: 'Posts titles.',
            explanation: 'The address is fixed.',
          },
          {
            severity: 'info',
            rule: '',
            file: 'manifest.json',
            line: null,
            message: 'Asks to read the vault.',
            explanation: '',
          },
        ],
      },
    ])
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
