import { describe, expect, it } from 'vitest'
import { shallowRef } from 'vue'
import { asFailure, asValue } from '@numen/result'
import { answerNotes, type NoteCore } from '@/testing/noteCore'
import { convertErrorCode } from './errorCode'
import { createNoteEditor } from './noteEditor'

describe('what a failed call is reported as', () => {
  it.each([
    ['notFound', 'unreadable'],
    ['alreadyExists', 'unreadable'],
    ['invalidName', 'unreadable'],
    ['tooLarge', 'tooLarge'],
    ['notANote', 'notANote'],
    ['notText', 'notText'],
    ['bodyUnwritable', 'bodyUnwritable'],
    ['unreadable', 'unreadable'],
    ['unreachable', 'unreachable'],
  ])('turns %s into %s', (from, expected) => {
    expect(convertErrorCode(from)).toBe(expected)
  })
})

describe('the editor of a note', () => {
  const create = (core: Partial<NoteCore>) => createNoteEditor(answerNotes(core), shallowRef(''))

  it('reads the prose and the file it came from', async () => {
    const editor = create({ read: async () => asValue({ body: 'text', at: '1:0: 1 v1' }) })

    expect(await editor.read('Note.md')).toEqual(asValue({ text: 'text', at: '1:0: 1 v1' }))
  })

  it('names no file where the answer names none', async () => {
    const editor = create({
      read: async () => asValue({ body: 'text' }),
      write: async () => asValue({ body: '' }),
    })

    expect(await editor.read('Note.md')).toEqual(asValue({ text: 'text', at: '' }))
    expect(await editor.write('Note.md', 'text', null)).toEqual(asValue(''))
  })

  it('writes over the version it is given and answers the file it wrote', async () => {
    const sent: unknown[] = []
    const editor = create({
      write: async (...request) => {
        sent.push(request)
        return asValue({ body: '', at: '1:0: 2 v2' })
      },
    })

    const written = await editor.write('Note.md', 'mine', { text: 'one', at: '1:0: 1 v1' })

    expect(written).toEqual(asValue('1:0: 2 v2'))
    expect(sent).toEqual([['Note.md', 'mine', { prose: 'one', stat: '1:0: 1 v1' }, true]])
  })

  it('says that a note is not there, and names any other failure as the window does', async () => {
    const missing = create({
      read: async () => asFailure('notFound'),
      write: async () => asFailure('notFound'),
    })
    const failing = create({
      read: async () => asFailure('alreadyExists'),
      write: async () => asFailure('invalidName'),
    })

    expect(await missing.read('Note.md')).toEqual(asFailure('notFound'))
    expect(await missing.write('Note.md', 'text', null)).toEqual(asFailure('notFound'))
    expect(await failing.read('Note.md')).toEqual(asFailure('unreadable'))
    expect(await failing.write('Note.md', 'text', null)).toEqual(asFailure('unreadable'))
  })
})
