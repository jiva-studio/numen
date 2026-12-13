import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Component } from 'vue'
import {
  createMockDialogHost,
  createMockHostServices,
  createMockPluginContext,
} from '@numen/plugin-sdk/testing'
import { activate } from './index'
import AcceptInvitationDialog from './shares/ui/AcceptInvitationDialog.vue'
import ShareInvitationDialog from './shares/ui/ShareInvitationDialog.vue'

const LINK_ID = 'link-1'

const ANSWERS: Readonly<Record<string, unknown>> = {
  StartShareInvitation: { id: LINK_ID, link: 'numen://share/abc', expiresAt: '' },
  ListShareInvitations: { invitations: [{ id: LINK_ID, folder: 'Food', vaultId: '' }] },
  ListShareRequests: { requests: [] },
  ListShares: { shares: [] },
  AcceptShareInvitation: { requestId: 'request-1' },
  GetShareInvitationStatus: { phase: 'waiting' },
}

const calls: string[] = []

beforeEach(() => {
  vi.useFakeTimers()
  calls.length = 0
  vi.stubGlobal('fetch', (url: string | URL | Request) => {
    const method = String(url).split('/').at(-1) ?? ''
    calls.push(method)
    return Promise.resolve(
      Response.json(
        ANSWERS[method] ?? {
          hasIdentity: false,
          isSyncChosen: false,
          isReachable: true,
          items: [],
          subscriptionChanges: 0,
          catalogChanges: 0,
        },
      ),
    )
  })
})

afterEach(() => {
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

const setup = () => {
  const dialogs = createMockDialogHost()
  const context = createMockPluginContext({ pluginId: 'md.numen.tools.sync' })
  activate(context, createMockHostServices({ dialogs }))
  return { context, dialogs }
}

const getCommand = (context: ReturnType<typeof setup>['context'], id: string) =>
  context.getRegisteredCommands().find((one) => one.id === id)

const mountDialog = async (dialogs: ReturnType<typeof setup>['dialogs'], index = 0) => {
  const wrapper = mount(dialogs.getOpened().at(index)?.component as Component)
  await flushPromises()
  return wrapper
}

const countCalls = (method: string): number => calls.filter((one) => one === method).length

describe('the command "Share..."', () => {
  it('opens the dialog of the folder it was run on', async () => {
    const { context, dialogs } = setup()

    await getCommand(context, 'share.open')?.handler({ path: 'Food' } as never)
    const wrapper = await mountDialog(dialogs)

    expect(dialogs.getOpened()).toHaveLength(1)
    expect(wrapper.getComponent(ShareInvitationDialog).props('state')).toMatchObject({
      target: { folder: 'Food' },
    })
    wrapper.unmount()
    context.dispose()
  })

  it('has one dialog for each run and closes it with the button Done or Cancel', async () => {
    const { context, dialogs } = setup()
    const command = getCommand(context, 'share.open')
    await command?.handler({ path: 'Food' } as never)
    await command?.handler({ path: 'Drinks' } as never)
    expect(dialogs.getOpened()).toHaveLength(2)
    const wrapper = await mountDialog(dialogs)

    wrapper.getComponent(ShareInvitationDialog).props('state').close()

    expect(dialogs.getOpened()).toHaveLength(1)
    wrapper.unmount()
    context.dispose()
  })

  it('stops asking whether the link lives once the dialog is closed', async () => {
    const { context, dialogs } = setup()
    await getCommand(context, 'share.open')?.handler({ path: 'Food' } as never)
    const wrapper = await mountDialog(dialogs)
    await vi.advanceTimersByTimeAsync(4000)
    const asked = countCalls('ListShareInvitations')
    expect(asked).toBeGreaterThan(1)

    wrapper.unmount()
    await vi.advanceTimersByTimeAsync(10_000)

    expect(countCalls('ListShareInvitations')).toBe(asked)
    context.dispose()
  })
})

describe('the command "Accept a shared folder..."', () => {
  it('opens the dialog that asks for the link, and closes it with Cancel or Done', async () => {
    const { context, dialogs } = setup()

    await getCommand(context, 'share.accept')?.handler({} as never)
    const wrapper = await mountDialog(dialogs)

    expect(dialogs.getOpened()).toHaveLength(1)
    const view = wrapper.getComponent(AcceptInvitationDialog).props('view')
    expect(view.phase).toBe('link')
    view.close()
    expect(dialogs.getOpened()).toHaveLength(0)
    wrapper.unmount()
    context.dispose()
  })

  it('stops following the request once the dialog is closed', async () => {
    const { context, dialogs } = setup()
    await getCommand(context, 'share.accept')?.handler({} as never)
    const wrapper = await mountDialog(dialogs)
    const view = wrapper.getComponent(AcceptInvitationDialog).props('view')
    view.text = 'numen://share/abc'
    await view.accept()
    await vi.advanceTimersByTimeAsync(3000)
    const asked = countCalls('GetShareInvitationStatus')
    expect(asked).toBeGreaterThan(1)

    wrapper.unmount()
    await vi.advanceTimersByTimeAsync(10_000)

    expect(countCalls('GetShareInvitationStatus')).toBe(asked)
    context.dispose()
  })
})
