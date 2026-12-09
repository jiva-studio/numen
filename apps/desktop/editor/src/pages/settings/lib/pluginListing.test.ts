import { describe, expect, it } from 'vitest'
import { createMockPluginInfo } from '@numen/plugin-manager/testing'
import { createCatalogEntry } from '@/testing/settings/installation'
import { createManagedFromEntries } from './pluginListing'

describe('the listing of a catalog entry', () => {
  it('reads the lowercase category, the feature and the tab kinds of an entry', () => {
    const [result] = createManagedFromEntries(
      [createMockPluginInfo('notes', 'notes')],
      [
        createCatalogEntry('notes', {
          category: 'Editors',
          feature: 'Markdown notes',
          tabKinds: ['note', 'reader:markdown'],
        }),
      ],
    )

    expect(result).toMatchObject({
      id: 'notes',
      category: 'editors',
      feature: 'Markdown notes',
      tabKinds: ['note', 'reader:markdown'],
    })
  })

  it('marks only an available entry as available', () => {
    const available = createManagedFromEntries(
      [],
      [createCatalogEntry('a', { isAvailable: true }), createCatalogEntry('b')],
    )

    expect(available.map((one) => one.id)).toStrictEqual(['a'])
  })
})

describe('createManagedFromEntries', () => {
  it('lists the installed plugin with its entry, then the entries on offer', () => {
    const merged = createManagedFromEntries(
      [createMockPluginInfo('a', 'A')],
      [
        createCatalogEntry('a', { category: 'views' }),
        createCatalogEntry('b', { isAvailable: true }),
      ],
    )

    expect(merged.map((one) => [one.id, one.category, one.info === undefined])).toStrictEqual([
      ['a', 'views', false],
      ['b', '', true],
    ])
  })
})

describe('the security of a catalog entry', () => {
  const leak = 'Sends opened books to a third-party server'

  it('marks the installed version revoked whatever version the entry has', () => {
    const [pdf] = createManagedFromEntries(
      [createMockPluginInfo('org.example.pdf', 'PDF Reader', { version: '1.0.0' })],
      [
        createCatalogEntry('org.example.pdf', {
          version: '2.0.0',
          auditStatus: 'pass',
          revocations: [{ version: '1.0.0', reason: leak }],
        }),
      ],
    )

    expect(pdf?.version).toBe('1.0.0')
    expect(pdf?.revocationReason).toBe(leak)
    expect(pdf?.auditStatus).toBeNull()
  })

  it('leaves the installed version alone when only another version is revoked', () => {
    const [pdf] = createManagedFromEntries(
      [createMockPluginInfo('org.example.pdf', 'PDF Reader', { version: '1.0.0' })],
      [
        createCatalogEntry('org.example.pdf', {
          revocations: [{ version: '2.0.0', reason: leak }],
        }),
      ],
    )

    expect(pdf?.revocationReason).toBeNull()
  })

  it('passes the audit and the provenance of the installed version to the plugin manager', () => {
    const provenance = { commit: '4f0c2a9', commitUrl: 'https://example.org/commit/4f0c2a9' }
    const [pdf] = createManagedFromEntries(
      [createMockPluginInfo('org.example.pdf', 'PDF Reader')],
      [createCatalogEntry('org.example.pdf', { auditStatus: 'fail', provenance })],
    )

    expect(pdf?.auditStatus).toBe('fail')
    expect(pdf?.provenance).toStrictEqual(provenance)
  })

  it('passes the audits of every version to the plugin manager', () => {
    const audit = {
      version: '2.0.0',
      commit: '4f0c2a9',
      auditedAt: '2026-12-05T10:00:00Z',
      status: 'pass' as const,
      reviewer: 'Example Model',
      summary: 'Reads books and opens no network connection.',
      charsRead: 4000,
      charsTotal: 4000,
      findings: [],
    }
    const [pdf] = createManagedFromEntries(
      [createMockPluginInfo('org.example.pdf', 'PDF Reader', { version: '1.0.0' })],
      [createCatalogEntry('org.example.pdf', { version: '1.0.0', audits: [audit] })],
    )

    expect(pdf?.audits).toStrictEqual([audit])
  })
})
