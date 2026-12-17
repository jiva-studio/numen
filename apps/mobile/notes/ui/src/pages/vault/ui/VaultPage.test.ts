/**
 * What the vault page shows when startup fails or the opening note cannot be fetched.
 */
import { describe, expect, it, vi } from 'vitest'
import { h } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { Code, ConnectError } from '@connectrpc/connect'
import { IonToast } from '@ionic/vue'
import { formatErrorMessage } from '@numen/result'
import type { NoteApi } from '@/entities/note'
import VaultPage from './VaultPage.vue'

function createNotesStub(overrides: Partial<NoteApi> = {}): NoteApi {
  return {
    getOpeningPath: vi.fn().mockResolvedValue(null),
    readNote: vi.fn().mockResolvedValue({ ok: true, value: { prose: '', stamp: null } }),
    writeNote: vi.fn().mockResolvedValue({ ok: true, value: null }),
    ...overrides,
  }
}

describe('VaultPage error display', () => {
  it('shows the carried sentence when getOpeningPath rejects with a ConnectError', async () => {
    const caughtError = new ConnectError('numen is still starting', Code.Unavailable)
    const notes = createNotesStub({
      getOpeningPath: vi.fn().mockRejectedValue(caughtError),
    })
    const page = mount(VaultPage, { props: { notes } })
    await flushPromises()

    const toast = page.getComponent(IonToast)
    expect(toast.props('isOpen')).toBe(true)
    expect(toast.props('message')).toBe('numen is still starting')

    page.unmount()
  })

  it('formats unexpected errors from getOpeningPath without leaking raw internals', async () => {
    const caughtError = new Error('ECONNREFUSED 127.0.0.1:45123')
    const notes = createNotesStub({
      getOpeningPath: vi.fn().mockRejectedValue(caughtError),
    })
    const page = mount(VaultPage, { props: { notes } })
    await flushPromises()

    const toast = page.getComponent(IonToast)
    expect(toast.props('isOpen')).toBe(true)
    expect(toast.props('message')).toBe(formatErrorMessage(caughtError))
    expect(toast.props('message')).not.toContain('ECONNREFUSED')

    page.unmount()
  })

  it('shows startError in the toast and emits clear-start-error on dismiss', async () => {
    const page = mount(VaultPage, {
      props: { notes: null, startError: 'Numen is not responding; retrying' },
    })
    await flushPromises()

    const toast = page.getComponent(IonToast)
    expect(toast.props('isOpen')).toBe(true)
    expect(toast.props('message')).toBe('Numen is not responding; retrying')

    toast.vm.$emit('did-dismiss')
    expect(page.emitted('clear-start-error')).toHaveLength(1)

    page.unmount()
  })
})

describe('VaultPage header', () => {
  it('opens Numen Sync from the action at the top of the vault', async () => {
    const page = mount(VaultPage, { props: { notes: createNotesStub() } })
    await flushPromises()

    const action = page.get('[data-testid="open-sync"]')
    expect(action.text()).toBe('Numen Sync')
    await action.trigger('click')

    expect(page.emitted('open-sync')).toHaveLength(1)
    page.unmount()
  })

  it('opens the vaults of the phone from the name of the vault at the top', async () => {
    const page = mount(VaultPage, { props: { notes: createNotesStub(), vaultName: 'Garden' } })
    await flushPromises()

    const name = page.get('[data-testid="open-vaults"]')
    expect(name.text()).toBe('Garden')
    await name.trigger('click')

    expect(page.emitted('open-vaults')).toHaveLength(1)
    page.unmount()
  })
})

describe('VaultPage tabs', () => {
  const mountWithTabs = (notes: NoteApi) =>
    mount(VaultPage, {
      props: { notes },
      attachTo: document.body,
      slots: {
        notes: ({ open, lastPath }: { open: (path: string) => void; lastPath: string | null }) =>
          h('button', { 'data-testid': 'pick-bread', onClick: () => open('Bread.md') }, lastPath ?? ''),
        plex: ({ lastPath }: { lastPath: string | null }) => h('p', { 'data-testid': 'plex-focus' }, lastPath ?? ''),
        note: ({ path }: { path: string }) => h('p', { 'data-testid': 'sheet' }, path),
      },
    })

  it('offers the Notes, Plex and Files tabs', async () => {
    const page = mountWithTabs(createNotesStub())
    await flushPromises()

    expect(page.get('[data-testid="tab-notes"]').text()).toBe('Notes')
    expect(page.get('[data-testid="tab-plex"]').text()).toBe('Plex')
    expect(page.get('[data-testid="tab-files"]').text()).toBe('Files')
    page.unmount()
  })

  it('shows no row of its own for the note the vault opens with', async () => {
    const page = mountWithTabs(createNotesStub({ getOpeningPath: vi.fn().mockResolvedValue('Cooking.md') }))
    await flushPromises()

    expect(page.find('[data-testid="note"]').exists()).toBe(false)
    page.unmount()
  })

  it('opens the note a tab requests and shows the last opened note in both tabs', async () => {
    const page = mountWithTabs(createNotesStub({ getOpeningPath: vi.fn().mockResolvedValue('Cooking.md') }))
    await flushPromises()
    expect(document.querySelector('[data-testid="sheet"]')?.textContent).toBe('Cooking.md')
    expect(page.get('[data-testid="plex-focus"]').text()).toBe('Cooking.md')

    await page.get('[data-testid="pick-bread"]').trigger('click')
    await flushPromises()

    expect(document.querySelector('[data-testid="sheet"]')?.textContent).toBe('Bread.md')
    expect(page.get('[data-testid="pick-bread"]').text()).toBe('Bread.md')
    expect(page.get('[data-testid="plex-focus"]').text()).toBe('Bread.md')
    page.unmount()
  })
})
