/**
 * What the application opens, with the native half and the core's side of the wire stood in for.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { Code, ConnectError } from '@connectrpc/connect'
import type * as Capacitor from '@capacitor/core'
import { CapacitorException } from '@capacitor/core'
import { IonModal, IonToast } from '@ionic/vue'
import { formatErrorMessage } from '@numen/result'
import { NoteSheet } from '@/pages/note-sheet'
import App from './App.vue'

const plugin = vi.hoisted(() => ({
  start: vi.fn(async () => ({ port: 45123, dir: '/data', token: 't0ken', syncService: 'test.sync.service' })),
}))

vi.mock('@capacitor/core', async (importOriginal) => ({
  ...(await importOriginal<typeof Capacitor>()),
  registerPlugin: () => plugin,
}))

function answerWith(answers: Record<string, object | ((body: Record<string, unknown>) => object)>) {
  vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
    const request = input instanceof Request ? input : new Request(String(input), init)
    const method = request.url.split('/').pop() ?? ''
    const handler = answers[method]
    const body =
      typeof handler === 'function' ? ((await request.json()) as Record<string, unknown>) : {}
    const payload = typeof handler === 'function' ? handler(body) : (handler ?? {})
    return new Response(JSON.stringify(payload), {
      headers: { 'content-type': 'application/json' },
    })
  })
}

beforeEach(() => {
  plugin.start.mockReset()
  plugin.start.mockResolvedValue({ port: 45123, dir: '/data', token: 't0ken', syncService: 'test.sync.service' })
})

afterEach(() => {
  vi.unstubAllGlobals()
  document.body.innerHTML = ''
})

describe('App startup and page wiring', () => {
  it('starts NumenCore once on mount and wires both VaultPage and FileTreePage to its clients', async () => {
    answerWith({
      GetOpeningNote: { note: { path: 'Physics.md' } },
      ListFiles: {
        entries: [
          { path: 'Physics.md', name: 'Physics.md', isNote: true },
          { path: 'Notes.md', name: 'Notes.md', isNote: true },
        ],
      },
      ReadNote: (body) => ({
        body: body.path === 'Notes.md' ? '# Notes\n' : '# Physics\n',
      }),
    })
    const app = mount(App, { attachTo: document.body })
    await flushPromises()

    expect(plugin.start).toHaveBeenCalledTimes(1)
    expect(app.getComponent(NoteSheet).props('path')).toBe('Physics.md')
    expect(document.querySelector('textarea')?.value).toBe('# Physics\n')

    app.getComponent(NoteSheet).vm.$emit('close')
    await flushPromises()
    expect(app.findComponent(NoteSheet).exists()).toBe(false)

    const notesRow = app
      .findAll('[data-testid="file-row"]')
      .find((row) => row.text().includes('Notes.md'))
    expect(notesRow).toBeDefined()
    await notesRow?.get('[data-testid="row-tap"]').trigger('click')
    await flushPromises()

    expect(app.getComponent(NoteSheet).props('path')).toBe('Notes.md')
    expect(document.querySelector('textarea')?.value).toBe('# Notes\n')
    expect(plugin.start).toHaveBeenCalledTimes(1)

    app.unmount()
  })

  it('opens the opening note and reopens it from its row once closed', async () => {
    answerWith({
      GetOpeningNote: { note: { path: 'Physics.md' } },
      ReadNote: { body: '# Physics\n' },
    })
    const app = mount(App, { attachTo: document.body })
    await flushPromises()

    expect(plugin.start).toHaveBeenCalledTimes(1)
    expect(app.getComponent(NoteSheet).props('path')).toBe('Physics.md')
    expect(document.querySelector('textarea')?.value).toBe('# Physics\n')

    app.getComponent(NoteSheet).vm.$emit('close')
    await flushPromises()
    expect(app.findComponent(NoteSheet).exists()).toBe(false)

    await app.get('[data-testid="note"]').trigger('click')
    await flushPromises()
    expect(app.getComponent(NoteSheet).props('path')).toBe('Physics.md')

    app.unmount()
  })

  it('opens no note and shows no row for a vault without an opening note', async () => {
    answerWith({})
    const app = mount(App, { attachTo: document.body })
    await flushPromises()

    expect(plugin.start).toHaveBeenCalledTimes(1)
    expect(app.findComponent(NoteSheet).exists()).toBe(false)
    expect(app.find('[data-testid="note"]').exists()).toBe(false)
    expect(app.getComponent(IonToast).props('isOpen')).toBe(false)
    expect(app.getComponent(IonToast).props('message')).toBe('')

    app.unmount()
  })

  it('shows the formatted error in the toast when NumenCore.start rejects', async () => {
    const caughtError = new ConnectError('numen is still starting', Code.Unavailable)
    plugin.start.mockRejectedValueOnce(caughtError)
    const app = mount(App, { attachTo: document.body })
    await flushPromises()

    const toast = app.getComponent(IonToast)
    expect(toast.props('isOpen')).toBe(true)
    expect(toast.props('message')).toBe('numen is still starting')

    app.unmount()
  })

  it('shows the generic formatted message when NumenCore.start rejects with a native exception', async () => {
    const caughtError = new CapacitorException(
      'mkdir /data/user/0/md.numen.sample/files/vault: permission denied',
    )
    plugin.start.mockRejectedValueOnce(caughtError)
    const app = mount(App, { attachTo: document.body })
    await flushPromises()

    const toast = app.getComponent(IonToast)
    expect(toast.props('isOpen')).toBe(true)
    expect(toast.props('message')).toBe(formatErrorMessage(caughtError))
    expect(toast.props('message')).not.toContain('permission denied')

    app.unmount()
  })
})

describe('App and Numen Sync', () => {
  it('opens Numen Sync over the vault from the action at its top and closes it when dismissed', async () => {
    answerWith({})
    const app = mount(App, { attachTo: document.body })
    await flushPromises()
    const isSyncOpen = () => app.findAllComponents(IonModal).some((modal) => modal.props('isOpen') === true)
    expect(isSyncOpen()).toBe(false)

    await app.get('[data-testid="open-sync"]').trigger('click')
    await flushPromises()
    expect(isSyncOpen()).toBe(true)

    const open = app.findAllComponents(IonModal).find((modal) => modal.props('isOpen') === true)
    open?.vm.$emit('didDismiss', new CustomEvent('didDismiss'))
    await flushPromises()
    expect(isSyncOpen()).toBe(false)

    app.unmount()
  })
})
