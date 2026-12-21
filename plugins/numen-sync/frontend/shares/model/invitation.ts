import { getCurrentScope, onScopeDispose, reactive, ref, shallowRef } from 'vue'
import { nav } from '@numen/ui'
import type { FolderSharesClient } from '../api/shares'
import type { FolderTarget, ShareInvitationClient, ShareRequest } from '../api/invitations'
import { getErrorMessage } from '../../api/failure'
import { createPoller, GLOBAL_TIMER, type Timer } from '../../api/polling'
import { getTimeLeftText } from '../lib/expiry'
import { createShareAnswers } from './shareAnswers'
import { readShareState, type SharePerson } from './shareState'

const REFRESH_MS = 2000

export interface InvitationViewOptions {
  readonly invitations: ShareInvitationClient
  readonly shares: FolderSharesClient
  readonly target: FolderTarget
  readonly vaultName?: string
  readonly close: () => void
  readonly now: () => Date
  readonly refreshMs?: number
  readonly timer?: Timer
  readonly writeClipboard?: (text: string) => Promise<void>
}

/** What the dialog "Share..." holds: the link to send, the device that asks to read, and the devices that read. */
export function createInvitationView(options: InvitationViewOptions) {
  const { invitations, shares, target, close, now, vaultName = '' } = options
  const name = target.folder.split('/').at(-1) || vaultName
  const id = ref('')
  const link = ref('')
  const expiresAt = ref('')
  const isStarting = ref(true)
  const isLinkAlive = ref(false)
  const request = shallowRef<ShareRequest | undefined>(undefined)
  const people = shallowRef<readonly SharePerson[]>([])
  const error = ref('')
  const poller = createPoller({
    timer: options.timer ?? GLOBAL_TIMER,
    delayMs: options.refreshMs ?? REFRESH_MS,
    onFail: fail,
  })

  if (getCurrentScope() !== undefined) onScopeDispose(poller.stop)

  function fail(failure: unknown): void {
    error.value = getErrorMessage(failure)
  }

  async function refresh(): Promise<void> {
    try {
      const state = await readShareState({ invitations, shares }, target, id.value)
      isLinkAlive.value = state.isLinkAlive
      request.value = state.request
      people.value = state.people
      error.value = ''
      poller.countSuccess()
    } catch (failure) {
      fail(failure)
      if (poller.countFailure()) return
    }
    if (isLinkAlive.value || request.value !== undefined) poller.runAgain(refresh)
  }

  async function start(): Promise<void> {
    try {
      const started = await invitations.startShareInvitation(target)
      id.value = started.id
      link.value = started.link
      expiresAt.value = started.expiresAt
    } catch (failure) {
      fail(failure)
      isStarting.value = false
      return
    }
    isStarting.value = false
    await refresh()
  }

  const shareAnswers = createShareAnswers({
    invitations,
    shares,
    target,
    getRequest: () => request.value,
    getLinkId: () => id.value,
    refresh,
    fail,
  })

  return reactive({
    target,
    name,
    link,
    expiresAt,
    isStarting,
    isLinkAlive,
    request,
    people,
    error,
    start,
    fail,
    ...shareAnswers,
    getTimeLeft: (): string => getTimeLeftText(expiresAt.value, now().getTime()),
    copyLink: (): Promise<void> =>
      (options.writeClipboard ?? ((text) => nav.clipboard.writeText(text)))(link.value),
    stop: poller.stop,
    close,
  })
}

export type InvitationView = ReturnType<typeof createInvitationView>
