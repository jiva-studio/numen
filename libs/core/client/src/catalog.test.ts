import { describe, expect, it } from 'vitest'
import { create } from '@bufbuild/protobuf'
import {
  ErrorCode,
  FindCatalogEntryByTabKindResponseSchema,
  GetCatalogEntryResponseSchema,
  GetCatalogReadmeResponseSchema,
  GetCatalogReportResponseSchema,
  ListCatalogAuditsResponseSchema,
  ListCatalogResponseSchema,
} from '@numen/protocol'
import { CATALOG_STATE, createPluginCatalog, type CatalogClient } from './catalog'
import { createMockCatalogEntry, createMockPluginCatalog } from './testing/mockCatalog'

const notes = createMockCatalogEntry('notes', { tabKinds: ['note'], feature: 'Markdown notes' })

const createClient = (overrides: Partial<CatalogClient> = {}): CatalogClient => ({
  listCatalog: () =>
    Promise.resolve(
      create(ListCatalogResponseSchema, {
        entries: [notes],
        sourceErrors: [{ source: 'remote', message: 'offline' }],
        revocations: [
          { id: 'org.example.pdf', version: '1.0.0', reason: 'Sends opened books away' },
        ],
      }),
    ),
  getCatalogEntry: () => Promise.resolve(create(GetCatalogEntryResponseSchema, { entry: notes })),
  findCatalogEntryByTabKind: () =>
    Promise.resolve(create(FindCatalogEntryByTabKindResponseSchema, { entry: notes })),
  getCatalogReadme: () => Promise.resolve(create(GetCatalogReadmeResponseSchema, {})),
  listCatalogAudits: () => Promise.resolve(create(ListCatalogAuditsResponseSchema, {})),
  getCatalogReport: () => Promise.resolve(create(GetCatalogReportResponseSchema, {})),
  ...overrides,
})

describe('createPluginCatalog', () => {
  it('lists the entries with the revoked versions and the sources that failed', async () => {
    const answer = await createPluginCatalog(createClient()).list()

    expect(answer.ok).toBe(true)
    if (!answer.ok) return
    expect(answer.value.entries.map((one) => one.id)).toStrictEqual(['notes'])
    expect(answer.value.sourceErrors).toHaveLength(1)
    expect(answer.value.revocations.map((one) => [one.id, one.version, one.reason])).toStrictEqual([
      ['org.example.pdf', '1.0.0', 'Sends opened books away'],
    ])
  })

  it('returns the entry that provides a kind of tab', async () => {
    const askedKinds: Array<string | undefined> = []
    const client = createClient({
      findCatalogEntryByTabKind: (req) => {
        askedKinds.push(req.kind)
        return Promise.resolve(create(FindCatalogEntryByTabKindResponseSchema, { entry: notes }))
      },
    })
    const answer = await createPluginCatalog(client).findByTabKind('note')

    expect(askedKinds).toStrictEqual(['note'])
    expect(answer.ok).toBe(true)
    if (!answer.ok) return
    expect(answer.value.entry.contributes?.feature).toBe('Markdown notes')
  })

  it('reads the README of a plugin by its id', async () => {
    const askedIds: Array<string | undefined> = []
    const client = createClient({
      getCatalogReadme: (req) => {
        askedIds.push(req.id)
        return Promise.resolve(create(GetCatalogReadmeResponseSchema, { text: '# Notes' }))
      },
    })

    const answer = await createPluginCatalog(client).getReadme('notes')

    expect(askedIds).toStrictEqual(['notes'])
    expect(answer).toStrictEqual({ ok: true, value: '# Notes' })
  })

  it('reads the audits of a plugin page by page', async () => {
    const asked: Array<[string, string]> = []
    const pages: Record<string, { versions: string[]; next: string }> = {
      '': { versions: ['3.0.0', '2.0.0'], next: '2' },
      '2': { versions: ['1.0.0'], next: '' },
    }
    const client = createClient({
      listCatalogAudits: (req) => {
        asked.push([req.id ?? '', req.pageToken ?? ''])
        const page = pages[req.pageToken ?? ''] ?? { versions: [], next: '' }
        return Promise.resolve(
          create(ListCatalogAuditsResponseSchema, {
            audits: page.versions.map((version) => ({ version, status: 'pass' })),
            nextPageToken: page.next,
          }),
        )
      },
    })

    const answer = await createPluginCatalog(client).listAudits('notes')

    expect(asked).toStrictEqual([
      ['notes', ''],
      ['notes', '2'],
    ])
    if (!answer.ok) throw new Error(answer.error.message)
    expect(answer.value.map((one) => one.version)).toStrictEqual(['3.0.0', '2.0.0', '1.0.0'])
  })

  it('reads the report of a plugin by its id', async () => {
    const askedIds: Array<string | undefined> = []
    const client = createClient({
      getCatalogReport: (req) => {
        askedIds.push(req.id)
        return Promise.resolve(
          create(GetCatalogReportResponseSchema, {
            report: { checks: [{ id: 'license', status: 'pass', detail: 'MIT' }] },
          }),
        )
      },
    })

    const answer = await createPluginCatalog(client).getReport('notes')

    expect(askedIds).toStrictEqual(['notes'])
    if (!answer.ok) throw new Error(answer.error.message)
    expect(answer.value.checks.map((one) => [one.id, one.status, one.detail])).toStrictEqual([
      ['license', 'pass', 'MIT'],
    ])
  })

  it('reads an empty report where the core answers none', async () => {
    const answer = await createPluginCatalog(createClient()).getReport('notes')

    if (!answer.ok) throw new Error(answer.error.message)
    expect(answer.value.releases).toStrictEqual([])
    expect(answer.value.quality).toBeUndefined()
  })

  it('reports the report unavailable when the core cannot answer', async () => {
    const client = createClient({ getCatalogReport: () => Promise.reject(new Error('offline')) })

    const answer = await createPluginCatalog(client).getReport('notes')

    expect(answer.ok).toBe(false)
    if (answer.ok) return
    expect(answer.error.error).toBe('unavailable')
  })

  it('gets the entry for a requested plugin id', async () => {
    const askedIds: Array<string | undefined> = []
    const client = createClient({
      getCatalogEntry: (req) => {
        askedIds.push(req.id)
        return Promise.resolve(create(GetCatalogEntryResponseSchema, { entry: notes }))
      },
    })
    const answer = await createPluginCatalog(client).get('notes')

    expect(askedIds).toStrictEqual(['notes'])
    expect(answer.ok).toBe(true)
  })

  it('reports not-found when the catalog has no entry for the kind', async () => {
    const client = createClient({
      findCatalogEntryByTabKind: () =>
        Promise.resolve(
          create(FindCatalogEntryByTabKindResponseSchema, {
            error: ErrorCode.NOT_FOUND,
            entry: notes,
          }),
        ),
    })

    const answer = await createPluginCatalog(client).findByTabKind('missing')

    expect(answer).toStrictEqual({
      ok: false,
      error: { error: 'notFound', message: 'not found', sourceErrors: [] },
    })
  })

  it('reports not-found for an id no source lists', async () => {
    const client = createClient({
      getCatalogEntry: () =>
        Promise.resolve(create(GetCatalogEntryResponseSchema, { error: ErrorCode.UNSPECIFIED })),
    })

    const answer = await createPluginCatalog(client).get('missing')

    expect(answer.ok).toBe(false)
  })

  it('reports unavailable for an unmapped error code even when an entry is present', async () => {
    const unknownCode = 999 as ErrorCode
    const client = createClient({
      getCatalogEntry: () =>
        Promise.resolve(
          create(GetCatalogEntryResponseSchema, { error: unknownCode, entry: notes }),
        ),
    })

    const answer = await createPluginCatalog(client).get('notes')

    expect(answer.ok).toBe(false)
    expect(!answer.ok && answer.error.error).toBe('unavailable')
    expect(!answer.ok && answer.error.message).toMatch(/\S/)
  })

  it('reports unavailable when a call fails', async () => {
    const client = createClient({
      listCatalog: () => Promise.reject(new Error('connection lost')),
      getCatalogEntry: () => Promise.reject(new Error('connection lost')),
      findCatalogEntryByTabKind: () => Promise.reject(new Error('connection lost')),
    })
    const catalog = createPluginCatalog(client)

    for (const answer of [
      await catalog.list(),
      await catalog.get('notes'),
      await catalog.findByTabKind('note'),
    ]) {
      expect(answer.ok).toBe(false)
      if (!answer.ok) expect(answer.error.error).toBe('unavailable')
    }
  })
})

describe('createMockPluginCatalog', () => {
  it('finds the plugin that provides a kind and records the question', async () => {
    const catalog = createMockPluginCatalog([
      createMockCatalogEntry('off', { state: CATALOG_STATE.DISABLED, tabKinds: ['off-kind'] }),
    ])

    const found = await catalog.findByTabKind('off-kind')
    const missing = await catalog.findByTabKind('other')

    expect(found.ok && found.value.entry.id).toBe('off')
    expect(missing.ok).toBe(false)
    expect(catalog.getAskedKinds()).toStrictEqual(['off-kind', 'other'])
  })

  it('gets an entry by id and follows the entries set by a test', async () => {
    const catalog = createMockPluginCatalog()

    expect((await catalog.get('a')).ok).toBe(false)
    catalog.setEntries([createMockCatalogEntry('a')])

    expect((await catalog.get('a')).ok).toBe(true)
    const listing = await catalog.list()
    expect(listing.ok && listing.value.entries).toHaveLength(1)
  })
})
