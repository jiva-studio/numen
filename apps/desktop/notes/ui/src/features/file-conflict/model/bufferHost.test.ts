import { describe, expect, it, vi } from 'vitest'
import { UnsavedBuffersError } from '@numen/plugin-host'
import { asFailure, asValue } from '@numen/result'
import { createOpenBuffers } from '@/shared/model/buffer'
import { createTextFile } from '@/testing/textFile'
import { createBufferFlushHandler } from './bufferFlush'
import { createBufferHost, type BufferHostDeps } from './bufferHost'
import { createFileFlush } from './flush'

const createHost = (fileFlush: BufferHostDeps['fileFlush']) =>
  createBufferHost({ buffers: createOpenBuffers(), fileFlush })

const createFlush = () => {
  const remove = vi.fn(() => true)
  return {
    remove,
    fileFlush: { addHandler: vi.fn(() => remove) },
  }
}

const requestQuit = () => ({
  watchWindowClose: async function* () {
    yield { token: '1', flush: true }
    await new Promise(() => undefined)
  },
  reportPendingWork: vi.fn(() => Promise.resolve()),
})

const settle = async () => {
  for (let i = 0; i < 10; i++) await new Promise((done) => setTimeout(done, 0))
}

describe('the text a plugin could not write when the window quits', () => {
  it('is shown to the person by plugin and name, and kept or given up as the plugin says', async () => {
    const quits = requestQuit()
    const fileFlush = createFileFlush(quits)
    const settled: string[] = []
    const flush = () =>
      Promise.reject(
        new UnsavedBuffersError(
          [
            {
              name: 'Decks.md',
              keep: async () => {
                settled.push('keep')
              },
              take: async () => {
                settled.push('take')
              },
            },
          ],
          'md.numen.flashcards-studio',
        ),
      )
    createHost(fileFlush).addFlushHandler(flush)

    fileFlush.start().catch(() => undefined)
    await settle()
    fileFlush.close()

    expect(fileFlush.conflicts.value.map((one) => one.note)).toEqual([
      'md.numen.flashcards-studio: Decks.md',
    ])
    expect(quits.reportPendingWork).toHaveBeenCalledWith('1', 'unsaved')
    await fileFlush.conflicts.value[0]?.keep()
    expect(settled).toEqual(['keep'])
    await fileFlush.conflicts.value[0]?.take()
    expect(settled).toEqual(['keep', 'take'])
  })

  it('names the file without a plugin prefix when pluginId is empty and rethrows non-UnsavedBuffersError', async () => {
    const quits = requestQuit()
    const fileFlush = createFileFlush(quits)
    createHost(fileFlush).addFlushHandler(() =>
      Promise.reject(
        new UnsavedBuffersError(
          [{ name: 'Plain.md', keep: async () => undefined, take: async () => undefined }],
          '',
        ),
      ),
    )
    createHost(fileFlush).addFlushHandler(() => Promise.reject(new Error('unexpected failure')))

    fileFlush.start().catch(() => undefined)
    await settle()
    fileFlush.close()

    expect(fileFlush.conflicts.value.map((one) => one.note)).toEqual(['Plain.md'])
    expect(quits.reportPendingWork).toHaveBeenCalledWith('1', 'unsaved')
  })
})

describe('the work a plugin finishes before the window quits', () => {
  it('is taken by the window, and release again', () => {
    const { fileFlush, remove } = createFlush()
    const handler = () => Promise.resolve()

    const added = createHost(fileFlush).addFlushHandler(handler)
    expect(fileFlush.addHandler).toHaveBeenCalledOnce()
    expect(remove).not.toHaveBeenCalled()

    added.dispose()
    expect(remove).toHaveBeenCalledOnce()
  })
})

describe('a file a plugin opens through the window', () => {
  const openFile = async () => {
    const quits = requestQuit()
    const fileFlush = createFileFlush(quits)
    const buffers = createOpenBuffers()
    fileFlush.addHandler(createBufferFlushHandler(buffers))
    const file = createTextFile({ 'lists/todo.txt': 'Milk' })
    const buffer = createBufferHost({ buffers, fileFlush }).open(
      'md.numen.text',
      'lists/todo.txt',
      file.editor,
    )
    await settle()
    const quit = async () => {
      fileFlush.start().catch(() => undefined)
      await settle()
    }
    return { quits, fileFlush, buffers, file, buffer, quit }
  }

  it('is written when the window quits', async () => {
    const { quits, file, buffer, quit } = await openFile()
    file.type('Milk and bread')
    buffer.recordEdit()

    await quit()

    expect(file.files.get('lists/todo.txt')).toBe('Milk and bread')
    expect(quits.reportPendingWork).toHaveBeenCalledExactlyOnceWith('1', 'written')
  })

  it('is named by its plugin and its present path when its text could not be written', async () => {
    const { quits, fileFlush, buffers, file, buffer, quit } = await openFile()
    file.files.set('lists/shop.txt', 'Milk')
    file.files.delete('lists/todo.txt')
    buffers.applyPathChanges([], [{ from: 'lists/todo.txt', to: 'lists/shop.txt' }])
    await settle()
    file.answerWrites(() => asFailure('tooLarge'))
    file.type('Milk and bread')
    buffer.recordEdit()

    await quit()

    expect(quits.reportPendingWork).toHaveBeenCalledExactlyOnceWith('1', 'unsaved')
    expect(fileFlush.conflicts.value.map((one) => one.note)).toStrictEqual([
      'md.numen.text: lists/shop.txt',
    ])

    file.answerWrites(() => asValue('second'))
    await fileFlush.conflicts.value[0]?.keep()
    await settle()

    expect(quits.reportPendingWork).toHaveBeenLastCalledWith('1', 'written')
    expect(fileFlush.conflicts.value).toStrictEqual([])
  })

  it('raises no conflict after the person gives its text up', async () => {
    const { quits, fileFlush, file, buffer, quit } = await openFile()
    file.answerWrites(() => asFailure('tooLarge'))
    file.type('Milk and bread')
    buffer.recordEdit()
    await quit()

    await fileFlush.conflicts.value[0]?.take()
    await settle()

    expect(file.getScreenText()).toBe('Milk')
    expect(file.files.get('lists/todo.txt')).toBe('Milk')
    expect(quits.reportPendingWork).toHaveBeenLastCalledWith('1', 'written')
  })
})
