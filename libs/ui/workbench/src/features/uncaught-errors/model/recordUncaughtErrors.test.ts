import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, type App } from 'vue'
import { recordUncaughtErrors } from './recordUncaughtErrors'

const NoteList = defineComponent({
  name: 'NoteList',
  render() {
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

describe('recordUncaughtErrors', () => {
  let app: App
  let host: HTMLElement
  const consoleError = vi.spyOn(console, 'error')

  beforeEach(() => {
    consoleError.mockImplementation(() => undefined)
    host = document.createElement('div')
    document.body.append(host)
  })

  afterEach(() => {
    app.unmount()
    host.remove()
    consoleError.mockReset()
  })

  const startWindow = (
    component: ReturnType<typeof defineComponent>,
    record: (record: unknown) => unknown,
  ) => {
    app = createApp(component)
    recordUncaughtErrors(app, window, record)
    app.mount(host)
  }

  it('records an error a component throws while it renders, and shows it on the console', () => {
    const record = vi.fn()
    startWindow(NoteList, record)

    expect(record.mock.calls).toEqual([
      [
        errorOf('The note list could not be drawn', {
          info: expect.any(String),
          component: 'NoteList',
        }),
      ],
    ])
    expect(consoleError).toHaveBeenCalledWith(new Error('The note list could not be drawn'))
  })

  it('records an error a handler of a component throws on a click', () => {
    const record = vi.fn()
    startWindow(SaveButton, record)

    host.querySelector('button')?.click()

    expect(record.mock.calls).toEqual([
      [
        errorOf('The note could not be saved', {
          info: expect.any(String),
          component: 'SaveButton',
        }),
      ],
    ])
  })

  it('records an error an event listener of the page throws', () => {
    const record = vi.fn()
    startWindow(defineComponent({ render: () => h('div') }), record)
    const link = document.createElement('a')
    link.addEventListener('click', () => {
      throw new Error('The link has no address')
    })

    link.click()

    expect(record.mock.calls).toEqual([[errorOf('The link has no address')]])
  })

  it('records a rejection no one awaits', () => {
    const record = vi.fn()
    startWindow(defineComponent({ render: () => h('div') }), record)

    rejectUnawaited(new Error('The vault list did not load'))
    rejectUnawaited('The vault is locked')

    expect(record.mock.calls).toEqual([
      [errorOf('The vault list did not load')],
      [{ level: 'error', source: 'window', message: 'The vault is locked', properties: {} }],
    ])
  })

  it('records an error once when the recorder throws, and shows the failure on the console', () => {
    const failure = new Error('The log is closed')
    const record = vi.fn(() => {
      throw failure
    })
    startWindow(NoteList, record)

    expect(record).toHaveBeenCalledTimes(1)
    expect(consoleError).toHaveBeenCalledWith(failure)
  })

  it('records an error once when the recorder rejects, and shows the failure on the console', async () => {
    const failure = new Error('The log is closed')
    const record = vi.fn(() => Promise.reject(failure))
    startWindow(NoteList, record)

    await vi.waitFor(() => {
      expect(consoleError).toHaveBeenCalledWith(failure)
    })
    expect(record).toHaveBeenCalledTimes(1)
  })
})
