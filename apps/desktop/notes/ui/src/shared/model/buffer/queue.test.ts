import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { BufferEditor } from '@numen/plugin-host'
import { asFailure, asValue } from '@numen/result'
import type { Event } from './tab'
import { createBufferQueue } from './queue'

function rethrow(error: unknown): never {
  throw error
}

type Calls = Pick<BufferEditor, 'read' | 'write' | 'isSameText'>

describe('the queue of an open file', () => {
  const setup = (calls: Partial<Calls> = {}, isOpen = true) => {
    const turned: Event[] = []
    const resumeClosing = vi.fn()
    const queue = createBufferQueue({
      editor: {
        read: async () => asValue({ text: '', at: '' }),
        write: async () => asValue(''),
        isSameText: (found, sent) => found === sent,
        ...calls,
      },
      isOpen: () => isOpen,
      dispatch: (event) => turned.push(event),
      resumeClosing,
    })
    return { queue, turned, resumeClosing }
  }

  beforeEach(() => {
    vi.useFakeTimers()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  describe('its timer', () => {
    it('fires once, after the time it was armed for', () => {
      const { queue, turned } = setup()

      queue.startTimer(100)
      vi.advanceTimersByTime(99)
      expect(turned).toEqual([])
      vi.advanceTimersByTime(1)

      expect(turned).toEqual([{ kind: 'timerFired' }])
    })

    it('is replaced where the file is armed again', () => {
      const { queue, turned } = setup()

      queue.startTimer(100)
      queue.startTimer(300)
      vi.advanceTimersByTime(150)
      expect(turned).toEqual([])
      vi.advanceTimersByTime(150)

      expect(turned).toEqual([{ kind: 'timerFired' }])
    })

    it('is kept apart from the timer of another file', () => {
      const one = setup()
      const other = setup()

      one.queue.startTimer(100)
      other.queue.startTimer(100)
      one.queue.cancelTimer()
      vi.advanceTimersByTime(100)

      expect(one.turned).toEqual([])
      expect(other.turned).toEqual([{ kind: 'timerFired' }])
    })

    it('does not fire once disarmed', () => {
      const { queue, turned } = setup()

      queue.startTimer(100)
      queue.cancelTimer()
      vi.advanceTimersByTime(500)

      expect(turned).toEqual([])
    })
  })

  describe('flushing', () => {
    it('is done at once for a closed file, and asks nothing of it', async () => {
      const { queue, turned } = setup({}, false)

      await queue.flushPending()

      expect(turned).toEqual([])
    })

    it('asks the file to flush and waits until it is resolved', async () => {
      const { queue, turned } = setup()
      let isFinished = false

      const flushed = queue.flushPending().then(() => (isFinished = true))
      await Promise.resolve()
      expect(turned).toEqual([{ kind: 'flush' }])
      expect(isFinished).toBe(false)
      queue.resolveFlush()
      await flushed

      expect(isFinished).toBe(true)
    })

    it('is resolved only for the file named', async () => {
      const first = setup()
      const second = setup()
      let one = false
      let other = false
      const flushed = first.queue.flushPending().then(() => (one = true))
      second.queue
        .flushPending()
        .then(() => (other = true))
        .catch(rethrow)

      first.queue.resolveFlush()
      await flushed

      expect(one).toBe(true)
      expect(other).toBe(false)
    })

    it('is no trouble to resolve where no caller waits', () => {
      const { queue } = setup()

      expect(() => queue.resolveFlush()).not.toThrow()
    })
  })

  describe('forgetting a file', () => {
    it('stops its timer and resolves its flush', async () => {
      const { queue, turned } = setup()
      queue.startTimer(100)
      let isFinished = false
      const flushed = queue.flushPending().then(() => (isFinished = true))

      queue.discard()
      await flushed
      vi.advanceTimersByTime(500)

      expect(isFinished).toBe(true)
      expect(turned).toEqual([{ kind: 'flush' }])
    })
  })

  describe('a read', () => {
    it('passes the text and the file it came from to the tab', async () => {
      const { queue, turned } = setup({ read: async () => asValue({ text: 'text', at: 'v1' }) })

      await queue.read('Note.md', 3)

      expect(turned).toEqual([
        { kind: 'read', generation: 3, answer: { kind: 'body', body: 'text', at: 'v1' } },
      ])
    })

    it('reports a file that is not there as missing', async () => {
      const { queue, turned } = setup({ read: async () => asFailure('notFound') })

      await queue.read('Note.md', 2)

      expect(turned).toEqual([{ kind: 'read', generation: 2, answer: { kind: 'missing' } }])
    })

    it('reports any other failure by the code of the editor', async () => {
      const { queue, turned } = setup({ read: async () => asFailure('notText') })

      await queue.read('Note.md', 2)

      expect(turned).toEqual([
        { kind: 'read', generation: 2, answer: { kind: 'error', error: 'notText' } },
      ])
    })

    it('reports a call that threw as unreachable', async () => {
      const { queue, turned } = setup({
        read: async () => {
          throw new Error('down')
        },
      })

      await queue.read('Note.md', 4)

      expect(turned).toEqual([
        { kind: 'read', generation: 4, answer: { kind: 'error', error: 'unreachable' } },
      ])
    })
  })

  describe('a write', () => {
    const request = { path: 'Note.md', body: 'text', baseline: null, unansweredText: null }

    it('passes the file it wrote to the tab and lets a closing tab go on', async () => {
      const { queue, turned, resumeClosing } = setup({ write: async () => asValue('v2') })

      await queue.write(request)

      expect(turned).toEqual([{ kind: 'written', answer: { kind: 'ok', at: 'v2' } }])
      expect(resumeClosing).toHaveBeenCalledOnce()
    })

    it('reports a file that changed at every attempt as changed', async () => {
      const { queue, turned, resumeClosing } = setup({ write: async () => asFailure('changed') })

      await queue.write(request)

      expect(turned).toEqual([{ kind: 'written', answer: { kind: 'error', error: 'changed' } }])
      expect(resumeClosing).toHaveBeenCalledOnce()
    })

    it('reports a missing file with the path it was written to', async () => {
      const { queue, turned } = setup({ write: async () => asFailure('notFound') })

      await queue.write(request)

      expect(turned).toEqual([{ kind: 'written', answer: { kind: 'missing', path: 'Note.md' } }])
    })

    it('reports a call that threw as unanswered, and lets a closing tab go on', async () => {
      const { queue, turned, resumeClosing } = setup({
        write: async () => {
          throw new Error('down')
        },
      })

      await queue.write(request)

      expect(turned).toEqual([{ kind: 'written', answer: { kind: 'unanswered' } }])
      expect(resumeClosing).toHaveBeenCalledOnce()
    })

    it('sends nothing while it cannot read what became of a text that got no answer', async () => {
      const write = vi.fn(async () => asValue(''))
      const { queue, turned } = setup({
        read: async () => {
          throw new Error('down')
        },
        write,
      })

      await queue.write({ ...request, unansweredText: 'before' })

      expect(write).not.toHaveBeenCalled()
      expect(turned).toEqual([{ kind: 'written', answer: { kind: 'error', error: 'unreachable' } }])
    })
  })
})
