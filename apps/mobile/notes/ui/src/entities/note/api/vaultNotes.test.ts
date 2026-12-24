/**
 * The notes of the vault as the phone lends them to a plugin, read through the real note and search clients from a
 * core held in memory.
 */
import { describe, expect, it } from 'vitest'
import { NOTE_ERROR_CODE, NOTE_RELATION } from '@numen/core-client'
import { createCoreTransport } from '@numen/core-client/testing'
import { createMobileClients } from '@/shared/api/clients'
import { createNoteApi } from './notes'
import { createPhoneVaultNotes } from './vaultNotes'

/** The notes of the two vaults on the phone, by the id of the vault. */
const NOTES: Readonly<Record<string, readonly { path: string; title: string }[]>> = {
  kitchen: [
    { path: 'Bread.md', title: 'Bread' },
    { path: 'baking/Breadcrumbs.md', title: 'Breadcrumbs' },
    { path: 'Cooking.md', title: 'Cooking' },
  ],
  travel: [{ path: 'Bremen.md', title: 'Bremen' }],
}

interface NameMatch {
  readonly note: { path: string; title: string }
  readonly heading?: { text: string }
}

function createVaultNotes({
  isSearchBroken = false,
  matches,
}: { isSearchBroken?: boolean; matches?: NameMatch[] } = {}) {
  let openVault = 'kitchen'
  const searched: { query: string; limit: number }[] = []
  const asked: { paths: readonly string[]; depth: number }[] = []
  const written: { path: string; body: string; prose?: string; size?: bigint }[] = []
  const transport = createCoreTransport({
    vaultsService: {
      openVault: (request) => {
        openVault = request.id
        return {}
      },
    },
    search: {
      searchNames: ({ query, limit }) => {
        if (isSearchBroken) throw new Error('the index is closed')
        searched.push({ query, limit })
        if (matches) return { matches }
        const found = NOTES[openVault]?.filter(({ title }) => title.startsWith(query)) ?? []
        return { matches: found.map((note) => ({ note })) }
      },
    },
    notes: {
      listRelatedNotes: (request) => {
        asked.push({ paths: [...request.paths], depth: request.depth })
        return {
          graphs: request.paths.map((path) =>
            path === 'Cooking.md'
              ? {
                  focus: { path: 'Cooking.md', title: 'Cooking' },
                  relatedNotes: [
                    { note: { path: 'Bread.md', title: 'Bread' }, relation: NOTE_RELATION.CHILD },
                  ],
                }
              : {},
          ),
        }
      },
      writeNote: (request) => {
        written.push({
          path: request.path,
          body: request.body,
          prose: request.baseline?.prose,
          size: request.baseline?.fileStat?.size,
        })
        if (request.path === 'Gone.md') return { error: NOTE_ERROR_CODE.NOT_FOUND }
        if (request.path === 'Soup.md') return {}
        return { fileStat: { path: request.path, size: 10n, mtime: 1800n } }
      },
      readNote: (request) => {
        if (request.path === 'Gone.md') return { error: NOTE_ERROR_CODE.NOT_FOUND }
        if (request.path === 'Bread.md') return { body: 'flour\n', fileStat: { path: 'Bread.md', size: 6n, mtime: 1700n } }
        return { body: request.path === 'Cooking.md' ? 'salt\n' : '' }
      },
    },
  })
  const clients = createMobileClients(transport)
  return {
    notes: createPhoneVaultNotes(clients.notes, createNoteApi(clients.notes), clients.search),
    vaults: clients.vaults,
    asked,
    searched,
    written,
  }
}

describe('createPhoneVaultNotes', () => {
  it('gives the plex the open note with its child', async () => {
    const { notes, asked } = createVaultNotes()

    const [graph] = await notes.listRelatedNotes(['Cooking.md'], 2)

    expect(asked).toStrictEqual([{ paths: ['Cooking.md'], depth: 2 }])
    expect(graph?.focus).toStrictEqual({ path: 'Cooking.md', title: 'Cooking' })
    expect(graph?.related).toMatchObject([{ path: 'Bread.md', title: 'Bread', relation: 'child' }])
  })

  it('answers a note the index does not know with an empty focus', async () => {
    const { notes } = createVaultNotes()

    const graphs = await notes.listRelatedNotes(['Cooking.md', 'Unknown.md'])

    expect(graphs.map((graph) => graph.focus.path)).toStrictEqual(['Cooking.md', ''])
    expect(graphs[1]?.related).toStrictEqual([])
  })

  it('reads the text of a note', async () => {
    const { notes } = createVaultNotes()

    expect((await notes.read('Cooking.md')).body).toBe('salt\n')
  })

  it('finds the notes whose titles start with the typed text, in any folder', async () => {
    const { notes } = createVaultNotes()

    expect(await notes.findNotes('Bre')).toStrictEqual([
      { path: 'Bread.md', title: 'Bread' },
      { path: 'baking/Breadcrumbs.md', title: 'Breadcrumbs' },
    ])
  })

  describe('finds each note once', () => {
    const bread = { path: 'Bread.md', title: 'Bread' }
    const bakedBread = { path: 'baking/Bread.md', title: 'Bread' }
    const cooking = { path: 'Cooking.md', title: 'Cooking' }
    const soup = { path: 'Soup.md', title: 'Soup' }

    it('when its title and a heading in it match, in the order of the search', async () => {
      const { notes } = createVaultNotes({
        matches: [
          { note: bread },
          { note: soup, heading: { text: 'Bread on the side' } },
          { note: bread, heading: { text: 'Bread' } },
          { note: cooking, heading: { text: 'Bread oven' } },
        ],
      })

      expect(await notes.findNotes('Bread')).toStrictEqual([bread, soup, cooking])
    })

    it('when only headings in it match', async () => {
      const { notes } = createVaultNotes({
        matches: [
          { note: cooking, heading: { text: 'Bread oven' } },
          { note: cooking, heading: { text: 'Bread knife' } },
        ],
      })

      expect(await notes.findNotes('Bread')).toStrictEqual([cooking])
    })

    it('when another folder has a note with the same title', async () => {
      const { notes } = createVaultNotes({
        matches: [
          { note: bread },
          { note: bakedBread },
          { note: bread, heading: { text: 'Bread' } },
          { note: bakedBread, heading: { text: 'Bread' } },
        ],
      })

      expect(await notes.findNotes('Bread')).toStrictEqual([bread, bakedBread])
    })
  })

  it('asks for twenty notes when the plugin names no number, and for the number it names', async () => {
    const { notes, searched } = createVaultNotes()

    await notes.findNotes('Bre')
    await notes.findNotes('Bre', 5)

    expect(searched).toStrictEqual([
      { query: 'Bre', limit: 20 },
      { query: 'Bre', limit: 5 },
    ])
  })

  it('finds only the notes of the vault that is open now', async () => {
    const { notes, vaults } = createVaultNotes()
    await notes.findNotes('Bre')

    await vaults.openVault({ id: 'travel' })

    expect(await notes.findNotes('Bre')).toStrictEqual([{ path: 'Bremen.md', title: 'Bremen' }])
  })

  it('fails when the search fails', async () => {
    const { notes } = createVaultNotes({ isSearchBroken: true })

    await expect(notes.findNotes('Bre')).rejects.toThrow()
  })

  it('reads a note with the version of the file it was read from', async () => {
    const { notes } = createVaultNotes()

    expect(await notes.read('Bread.md')).toStrictEqual({ body: 'flour\n', at: '6:0: 1700 Bread.md' })
  })

  it('reads a note the core gives no version of with none', async () => {
    const { notes } = createVaultNotes()

    expect(await notes.read('Cooking.md')).toStrictEqual({ body: 'salt\n' })
  })

  it('reads a note the vault does not hold as empty, with the reason', async () => {
    const { notes } = createVaultNotes()

    expect(await notes.read('Gone.md')).toStrictEqual({ body: '', error: 'it is not in the vault' })
  })

  it('gives no headings, no properties and makes no note, since the phone keeps none of them', async () => {
    const { notes } = createVaultNotes()

    expect(await notes.getHeadings(['Cooking.md'])).toStrictEqual(new Map())
    expect(await notes.readProperties('Cooking.md')).toStrictEqual({})
    expect(await notes.createUntitledNote()).toBe('')
  })

  it('writes the body against the text and the version it was read at, and gives the version written', async () => {
    const { notes, written } = createVaultNotes()

    const at = await notes.writeBody('Bread.md', 'flour, water\n', { body: 'flour\n', at: '6:0: 1700 Bread.md' })

    expect(at).toBe('10:0: 1800 Bread.md')
    expect(written).toStrictEqual([{ path: 'Bread.md', body: 'flour, water\n', prose: 'flour\n', size: 6n }])
  })

  it('gives no version when the core answers none', async () => {
    const { notes } = createVaultNotes()

    expect(await notes.writeBody('Soup.md', 'salt\n', { body: '', at: '0:0: 0 Soup.md' })).toBe('')
  })

  it('fails with the reason the core did not write the body', async () => {
    const { notes } = createVaultNotes()

    await expect(notes.writeBody('Gone.md', 'salt\n', { body: '', at: '0:0: 0 Gone.md' })).rejects.toThrow(
      'note not in the vault',
    )
  })
})
