/** A field of a card model renamed by the vault, and what the window says of it. */
import { shallowRef } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import { asFailure, asValue } from '@numen/plugin-sdk'
import { getErrorWords } from '../../../lib/wire/errors'
import type { Cards } from '../../../types'
import { t } from '../../../lib/t'
import { renameField } from './renameField'

type FieldRenameResult = Awaited<ReturnType<Cards['renameField']>>
type RenamedField = Extract<FieldRenameResult, { ok: true }>['value']

const getRenameAnswer = (overrides: Partial<RenamedField> = {}): FieldRenameResult =>
  asValue({ decks: [], cards: 0, notWritten: [], at: 'renamed', ...overrides })

const open = (answer: FieldRenameResult = getRenameAnswer(), written = 'version 2') => {
  const messages: { text: string; severity: string | undefined }[] = []
  const version = shallowRef('version 1')
  const renameOnVault = vi.fn<Cards['renameField']>(async () => answer)
  const rename = (from: string, to: string) =>
    renameField(
      { from, to },
      {
        cards: { renameField: renameOnVault },
        file: {
          version,
          getPath: () => 'Word.md',
          flush: async () => {
            version.value = written
          },
        },
        writeMessage: (text, severity) => {
          messages.push({ text, severity })
        },
      },
    )
  return { version, renameOnVault, rename, messages }
}

describe('renaming a field', () => {
  it('asks the vault for nothing where the name is unchanged or empty', async () => {
    const { rename, renameOnVault, messages } = open()

    await rename('Front', '')
    await rename('Front', 'Front')

    expect(renameOnVault).not.toHaveBeenCalled()
    expect(messages).toStrictEqual([])
  })

  it('names the version the unsaved text was written as, and is at the one the vault answers', async () => {
    const { rename, renameOnVault, version } = open()

    await rename('Front', 'Template')

    expect(renameOnVault).toHaveBeenCalledExactlyOnceWith(
      'Word.md',
      { from: 'Front', to: 'Template' },
      'version 2',
    )
    expect(version.value).toBe('renamed')
  })

  it('names no version where the tab knows none', async () => {
    const { rename, renameOnVault } = open(getRenameAnswer(), '')

    await rename('Front', 'Template')

    expect(renameOnVault.mock.calls[0]?.[2]).toBeNull()
  })

  it('counts the cards it reached and names the decks it did not', async () => {
    const { rename, messages } = open(
      getRenameAnswer({
        decks: ['Words.md'],
        cards: 3,
        notWritten: [{ path: 'Old.md', text: '' }],
      }),
    )

    await rename('Front', 'Template')

    expect(messages).toStrictEqual([
      { text: t('cardModel.renamed', { cards: 3, decks: 1 }), severity: undefined },
      { text: t('cardModel.notWritten', { paths: 'Old.md' }), severity: 'error' },
    ])
  })

  it('says nothing where the rename reached no card and missed no deck', async () => {
    const { rename, messages } = open()

    await rename('Front', 'Template')

    expect(messages).toStrictEqual([])
  })

  it.each([
    ['unreadable', getErrorWords('unreadable')],
    ['changed', t('cardModel.notRenamed')],
  ] as const)('says why the vault refused where it answers %s', async (error, text) => {
    const { rename, messages, version } = open(asFailure(error))

    await rename('Front', 'Template')

    expect(messages).toStrictEqual([{ text, severity: 'error' }])
    expect(version.value).toBe('version 2')
  })
})
