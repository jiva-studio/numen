/**
 * The notes of the vault as the phone lends them to a plugin, read through the real note client from a NoteService
 * held in memory.
 */
import { describe, expect, it } from 'vitest'
import { NOTE_RELATION } from '@numen/core-client'
import { createCoreTransport } from '@numen/core-client/testing'
import { createMobileClients } from '@/shared/api/clients'
import { createNoteApi } from './notes'
import { createPhoneVaultNotes } from './vaultNotes'

function createVaultNotes() {
  const asked: { paths: readonly string[]; depth: number }[] = []
  const transport = createCoreTransport({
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
      readNote: (request) => ({ body: request.path === 'Cooking.md' ? 'salt\n' : '' }),
    },
  })
  const clients = createMobileClients(transport)
  return { notes: createPhoneVaultNotes(clients.notes, createNoteApi(clients.notes)), asked }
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

  it('finds no note to link, since the phone has no search', async () => {
    const { notes } = createVaultNotes()

    expect(await notes.findNotes('Bre')).toStrictEqual([])
  })
})
