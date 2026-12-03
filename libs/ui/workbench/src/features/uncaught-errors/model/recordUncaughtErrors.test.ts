import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, type App } from 'vue'
import { recordUncaughtErrors } from './recordUncaughtErrors'

const NoteList = defineComponent({
  name: 'NoteList',
  setup: () => () => {
    throw new Error('The note list could not be drawn')
  },
})

const SaveButton = defineComponent({
  name: 'SaveButton',
  setup: () => () =>
    h('button', {
      onClick: () => {
        throw new Error('The note could not be saved')
      },
    }),
})

const Blank = defineComponent({ setup: () => () => h('div') })

const errorOf = (message: string, place: Record<string, string> = {}) => ({
  level: 'error',
  source: 'window',
  message,
  properties: { name: 'Error', stack: expect.stringContaining(message), ...place },
})

/** The browser's notice of a rejection no one awaited. */
const rejectUnawaited = (reason: unknown): void => {
  const promise = Promise.reject(reason)
  promise.catch(() => undefined)
  window.dispatchEvent(new PromiseRejectionEvent('unhandledrejection', { promise, reason }))
}

/** Lets the records queued by the errors so far be written. */
const settle = () => new Promise((resolve) => setTimeout(resolve, 0))

describe('recordUncaughtErrors', () => {
  let app: App
  let host: HTMLElement
  const uncaught: unknown[] = []
  const onUncaught = (event: ErrorEvent): void => {
    uncaught.push(event.error)
  }

  beforeEach(() => {
    host = document.createElement('div')
    document.body.append(host)
    window.addEventListener('error', onUncaught)
  })

  afterEach(() => {
    app.unmount()
    host.remove()
    window.removeEventListener('error', onUncaught)
    uncaught.length = 0
  })

  const startWindow = (
    component: ReturnType<typeof defineComponent>,
    record: (record: unknown) => unknown,
  ) => {
    app = createApp(component)
    recordUncaughtErrors(app, window, record)
    app.mount(host)
  }

  it('records an error a component throws while it renders, and reports it as uncaught', async () => {
    const record = vi.fn()
    startWindow(NoteList, record)
    await settle()

    expect(record.mock.calls).toEqual([
      [
        errorOf('The note list could not be drawn', {
          info: expect.any(String),
          component: 'NoteList',
        }),
      ],
    ])
    expect(uncaught).toEqual([new Error('The note list could not be drawn')])
  })

  it('records an error a handler of a component throws on a click', async () => {
    const record = vi.fn()
    startWindow(SaveButton, record)

    host.querySelector('button')?.click()
    await settle()

    expect(record.mock.calls).toEqual([
      [
        errorOf('The note could not be saved', {
          info: expect.any(String),
          component: 'SaveButton',
        }),
      ],
    ])
  })

  it('records an error an event listener of the page throws', async () => {
    const record = vi.fn()
    startWindow(Blank, record)
    const link = document.createElement('a')
    link.addEventListener('click', () => {
      throw new Error('The link has no address')
    })

    link.click()
    await settle()

    expect(record.mock.calls).toEqual([[errorOf('The link has no address')]])
  })

  it('records a rejection no one awaits', async () => {
    const record = vi.fn()
    startWindow(Blank, record)

    rejectUnawaited(new Error('The vault list did not load'))
    rejectUnawaited('The vault is locked')
    await settle()

    expect(record.mock.calls).toEqual([
      [errorOf('The vault list did not load')],
      [{ level: 'error', source: 'window', message: 'The vault is locked', properties: {} }],
    ])
  })

  it('records an error once when the recorder throws', async () => {
    const record = vi.fn(() => {
      throw new Error('The log is closed')
    })
    startWindow(NoteList, record)
    await settle()

    expect(record).toHaveBeenCalledTimes(1)
    expect(uncaught).toEqual([new Error('The note list could not be drawn')])
  })

  it('records an error once when the recorder rejects', async () => {
    const record = vi.fn(() => Promise.reject(new Error('The log is closed')))
    startWindow(NoteList, record)
    await settle()

    expect(record).toHaveBeenCalledTimes(1)
    expect(uncaught).toEqual([new Error('The note list could not be drawn')])
  })
})
