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
import { VaultsPage } from '@/pages/vaults'
import { VAULTS_FOLDER, createVaultsCore, stubVaultsFetch } from '@/shared/testing/vaultsCore'
import App from './App.vue'

const plugin = vi.hoisted(() => ({
  start: vi.fn(async () => ({ port: 45123, dir: '/data', token: 't0ken', syncService: 'test.sync.service' })),
}))

vi.mock('@capacitor/core', async (importOriginal) => ({
  ...(await importOriginal<typeof Capacitor>()),
  registerPlugin: () => plugin,
}))

type Answer = object | ((body: Record<string, unknown>) => object)

function answerWith(answers: Record<string, Answer>) {
  const requests: { method: string; body: Record<string, unknown> }[] = []
  vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
    const request = input instanceof Request ? input : new Request(String(input), init)
    const method = request.url.split('/').pop() ?? ''
    if (method === 'WatchVaultChanges') {
      const signal = init?.signal ?? request.signal
      const body = new ReadableStream<Uint8Array>({
        start: (controller) => {
          signal.addEventListener('abort', () =>
            controller.error(new DOMException('The operation was aborted.', 'AbortError')),
          )
        },
      })
      return new Response(body, { headers: { 'content-type': 'application/connect+json' } })
    }
    const text = await request.text()
    const body = (text === '' ? {} : JSON.parse(text)) as Record<string, unknown>
    requests.push({ method, body })
    const handler = answers[method]
    const payload = typeof handler === 'function' ? handler(body) : (handler ?? {})
    return new Response(JSON.stringify(payload), {
      headers: { 'content-type': 'application/json' },
    })
  })
  return { getBodies: (method: string) => requests.filter((one) => one.method === method).map((one) => one.body) }
}

const note = (path: string) => ({ path, name: path.split('/').pop(), isNote: true })

const getListedPaths = (app: { findAll: (selector: string) => { attributes: (name: string) => string | undefined }[] }) =>
  app.findAll('[data-testid="note-row"]').map((row) => row.attributes('data-path'))


beforeEach(() => {
  plugin.start.mockReset()
  plugin.start.mockResolvedValue({ port: 45123, dir: '/data', token: 't0ken', syncService: 'test.sync.service' })
})

afterEach(() => {
  vi.unstubAllGlobals()
  document.body.innerHTML = ''
})

describe('App startup and page wiring', () => {
  it('starts NumenCore once and lists each note of the vault once, the one it opens with included', async () => {
    answerWith({
      GetOpeningNote: { note: { path: 'Cooking.md' } },
      ListFiles: (body) =>
        body.path === 'Recipes'
          ? { entries: [note('Recipes/Soup.md')] }
          : {
              entries: [
                note('Cooking.md'),
                note('Bread.md'),
                { path: 'Recipes', name: 'Recipes', isFolder: true },
                { path: 'Guide.pdf', name: 'Guide.pdf', isAbsent: true },
              ],
            },
      ReadNote: { body: 'salt' },
    })
    const app = mount(App, { attachTo: document.body })
    await flushPromises()

    expect(plugin.start).toHaveBeenCalledTimes(1)
    expect(app.getComponent(NoteSheet).props('path')).toBe('Cooking.md')
    app.getComponent(NoteSheet).vm.$emit('close')
    await flushPromises()

    const listed = getListedPaths(app)
    expect([...listed].sort()).toStrictEqual(['Bread.md', 'Cooking.md', 'Recipes/Soup.md'])
    expect(app.find('[data-testid="note"]').exists()).toBe(false)
    expect(app.get('[data-testid="note-list"]').text()).not.toContain('Guide.pdf')

    app.unmount()
  })

  it('opens a note chosen from the list and keeps what the person writes', async () => {
    const core = answerWith({
      GetOpeningNote: { note: { path: 'Cooking.md' } },
      ListFiles: { entries: [note('Cooking.md'), note('Bread.md')] },
      ReadNote: (body) => ({ body: body.path === 'Bread.md' ? 'flour' : 'salt' }),
    })
    const app = mount(App, { attachTo: document.body })
    await flushPromises()
    app.getComponent(NoteSheet).vm.$emit('close')
    await flushPromises()

    await app.get('[data-testid="note-row"][data-path="Cooking.md"]').trigger('click')
    await flushPromises()
    expect(app.getComponent(NoteSheet).props('path')).toBe('Cooking.md')
    const editor = document.querySelector<HTMLTextAreaElement>('[data-testid="editor"]')
    expect(editor?.value).toBe('salt')

    if (editor) {
      editor.value = 'pepper'
      editor.dispatchEvent(new Event('input'))
    }
    await flushPromises()
    document.querySelector<HTMLElement>('[data-testid="keep"]')?.click()
    await flushPromises()

    expect(core.getBodies('WriteNote')).toMatchObject([{ path: 'Cooking.md', body: 'pepper' }])
    app.unmount()
  })

  it('opens the note the vault opens with and offers the Notes, Plex and Files tabs', async () => {
    answerWith({
      GetOpeningNote: { note: { path: 'Cooking.md' } },
      ListFiles: { entries: [note('Cooking.md')] },
      ReadNote: { body: 'salt' },
    })
    const app = mount(App, { attachTo: document.body })
    await flushPromises()

    expect(app.getComponent(NoteSheet).props('path')).toBe('Cooking.md')
    expect(app.get('[data-testid="tab-notes"]').text()).toBe('Notes')
    expect(app.get('[data-testid="tab-plex"]').text()).toBe('Plex')
    expect(app.get('[data-testid="tab-files"]').text()).toBe('Files')

    app.unmount()
  })

  it('lists a large file that is not downloaded in the Files tab', async () => {
    answerWith({
      ListFiles: (body) =>
        body.path === 'Books'
          ? { entries: [{ path: 'Books/Guide.pdf', name: 'Guide.pdf', isAbsent: true }] }
          : { entries: [note('Cooking.md'), { path: 'Books', name: 'Books', isFolder: true }] },
    })
    const app = mount(App, { attachTo: document.body })
    await flushPromises()

    const getFileRow = (name: string) =>
      app.findAll('[data-testid="file-row"]').find((row) => row.text().startsWith(name))
    await getFileRow('Books')?.get('[data-testid="row-tap"]').trigger('click')
    await flushPromises()

    expect(getFileRow('Guide.pdf')?.text()).toContain('Not downloaded')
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

describe('App and the vaults of the phone', () => {
  it('names the open vault at the top and shows the notes of the vault opened from the list', async () => {
    const core = createVaultsCore([
      { id: 'vault-1', name: 'numen', path: '/data/vault' },
      { id: 'vault-2', name: 'Garden', path: `${VAULTS_FOLDER}/Garden` },
    ])
    const notesOf: Record<string, readonly string[]> = { 'vault-1': ['Cooking.md'], 'vault-2': ['Seeds.md'] }
    vi.stubGlobal(
      'fetch',
      stubVaultsFetch(core, (method) =>
        method === 'ListFiles' ? { entries: (notesOf[core.getOpenId()] ?? []).map(note) } : {},
      ),
    )
    const app = mount(App, { attachTo: document.body })
    await flushPromises()
    expect(app.get('[data-testid="open-vaults"]').text()).toBe('numen')
    expect(getListedPaths(app)).toStrictEqual(['Cooking.md'])

    await app.get('[data-testid="open-vaults"]').trigger('click')
    await flushPromises()
    core.answer('OpenVault', { id: 'vault-2' })
    app.getComponent(VaultsPage).vm.$emit('opened', { id: 'vault-2', name: 'Garden' })
    await flushPromises()

    expect(app.findComponent(VaultsPage).exists()).toBe(false)
    expect(app.get('[data-testid="open-vaults"]').text()).toBe('Garden')
    expect(getListedPaths(app)).toStrictEqual(['Seeds.md'])
    app.unmount()
  })
})
