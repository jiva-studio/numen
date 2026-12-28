import { getCurrentScope, onScopeDispose, ref, shallowRef, type Ref, type ShallowRef } from 'vue'
import type { Result } from '@numen/result'
import { runInBackground } from '@numen/ui'
import { isLinkEnded, type LinkApi, type LinkReason, type PhoneLink } from '@/entities/identity'
import { formatError } from '@/shared/api/errors'
import { t, type TextKey } from '@/shared/lib/t'

/** How long the phone waits between two reads of the link. */
const READ_INTERVAL_MS = 500

/** How long a link may wait for its channel from the account server before it is cancelled. */
const CHANNEL_LIMIT_MS = 15_000

/** How many reads of the link may fail in a row before the phone stops reading it. */
const READ_FAILURE_LIMIT = 6

const waitFor = (ms: number, signal: AbortSignal): Promise<void> =>
  new Promise((resolve, reject) => {
    const timer = setTimeout(resolve, ms)
    signal.addEventListener('abort', () => {
      clearTimeout(timer)
      reject(signal.reason)
    })
  })

const REASONS: Readonly<Record<LinkReason, TextKey>> = {
  declined: 'deviceLink.reasons.declined',
  deviceHasIdentity: 'deviceLink.reasons.deviceHasIdentity',
  staleChain: 'deviceLink.reasons.staleChain',
  cancelled: 'deviceLink.reasons.cancelled',
  expired: 'deviceLink.reasons.expired',
  invalid: 'deviceLink.reasons.failed',
}

const getReasonText = (reason: LinkReason | undefined): string => t(REASONS[reason ?? 'invalid'])

/** What the reads of one link use and change. */
interface LinkReads {
  readonly api: LinkApi
  readonly wait: (ms: number, signal: AbortSignal) => Promise<void>
  readonly link: ShallowRef<PhoneLink | undefined>
  readonly problem: Ref<string>
}

async function readUntilEnded(reads: LinkReads, signal: AbortSignal): Promise<void> {
  const { api, link, problem } = reads
  let waitedForChannel = 0
  let failures = 0
  while (link.value !== undefined && !isLinkEnded(link.value)) {
    await reads.wait(READ_INTERVAL_MS, signal)
    const read = await api.getLink()
    if (signal.aborted) return
    if (!read.ok) {
      failures += 1
      if (failures < READ_FAILURE_LIMIT) continue
      problem.value = read.error
      return
    }
    failures = 0
    link.value = read.value
    waitedForChannel =
      read.value.phase === 'waitingForChannel' ? waitedForChannel + READ_INTERVAL_MS : 0
    if (waitedForChannel < CHANNEL_LIMIT_MS) continue
    problem.value = t('deviceLink.stalled')
    link.value = undefined
    await api.cancel()
    return
  }
  if (link.value?.phase === 'failed') problem.value = getReasonText(link.value.reason)
}

/**
 * The link of a device to the identity by a QR code. `showCode` starts the link of a new device on the phone that has
 * the identity: `link.qrText` is the code to draw, and the phase `confirmPeer` asks the person about the new device
 * (`link.peerName`, `link.peerFingerprint`). `readCode` starts to join the identity of the device whose code the camera
 * read: the phase `confirmAccount` asks the person about the identity (`link.accountFingerprint`). `answer` passes the
 * answer of the person to the question of the phase. The link is read every half second until it is `linked` or
 * `failed`; `problem` says why it did not start, failed, could not be read six times in a row, or waited for the account
 * server longer than 15 seconds, after which it is cancelled.
 * `stop`, and the end of the scope that called it, cancel the link in the core.
 */
export function useDeviceLink(
  api: LinkApi,
  wait: (ms: number, signal: AbortSignal) => Promise<void> = waitFor,
) {
  const link = shallowRef<PhoneLink | undefined>()
  const problem = ref('')
  const isBusy = ref(false)
  let reading: AbortController | undefined

  async function start(call: () => Promise<Result<PhoneLink, string>>): Promise<void> {
    await stop()
    const controller = new AbortController()
    reading = controller
    isBusy.value = true
    const started = await call()
    if (controller.signal.aborted) {
      if (started.ok) await api.cancel()
      return
    }
    isBusy.value = false
    if (!started.ok) {
      problem.value = started.error
      return
    }
    link.value = started.value
    runInBackground(
      readUntilEnded({ api, wait, link, problem }, controller.signal),
      (error: unknown) => {
        if (!controller.signal.aborted) problem.value = formatError(error)
      },
    )
  }

  /** Passes the answer of the person to the question of the link: about the new device, or about the identity offered. */
  async function answer(isApproved: boolean): Promise<void> {
    const phase = link.value?.phase
    if (isBusy.value || (phase !== 'confirmPeer' && phase !== 'confirmAccount')) return
    isBusy.value = true
    const answered =
      phase === 'confirmPeer' ? await api.decide(isApproved) : await api.confirmJoin(isApproved)
    isBusy.value = false
    if (!answered.ok) problem.value = answered.error
  }

  /** Stops reading the link, cancels it in the core while it goes on, and forgets it. */
  async function stop(): Promise<void> {
    reading?.abort()
    reading = undefined
    const current = link.value
    link.value = undefined
    problem.value = ''
    isBusy.value = false
    if (current !== undefined && !isLinkEnded(current)) await api.cancel()
  }

  if (getCurrentScope() !== undefined) {
    onScopeDispose(() => runInBackground(stop(), () => undefined))
  }

  return {
    link,
    problem,
    isBusy,
    showCode: () => start(() => api.showCode()),
    readCode: (text: string) => start(() => api.readCode(text)),
    answer,
    stop,
  }
}
