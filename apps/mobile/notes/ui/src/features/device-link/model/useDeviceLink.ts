import { getCurrentScope, onScopeDispose, ref, shallowRef } from 'vue'
import type { Result } from '@numen/result'
import { runInBackground } from '@numen/ui'
import { createLinkPoll, type LinkApi, type LinkReason, type PhoneLink } from '@/entities/identity'
import { t, type TextKey } from '@/shared/lib/t'

const REASONS: Readonly<Record<LinkReason, TextKey>> = {
  declined: 'deviceLink.reasons.declined',
  deviceHasIdentity: 'deviceLink.reasons.deviceHasIdentity',
  staleChain: 'deviceLink.reasons.staleChain',
  cancelled: 'deviceLink.reasons.cancelled',
  expired: 'deviceLink.reasons.expired',
  invalid: 'deviceLink.reasons.failed',
}

const getReasonText = (reason: LinkReason | undefined): string => t(REASONS[reason ?? 'invalid'])

/** The phone shows or scans a QR code and answers the question of the current phase. */
export function useDeviceLink(
  api: LinkApi,
  wait?: (ms: number, signal: AbortSignal) => Promise<void>,
) {
  const link = shallowRef<PhoneLink | undefined>()
  const problem = ref('')
  const isBusy = ref(false)
  let generation = 0

  const poll = createLinkPoll({
    read: () => api.getLink(),
    cancel: () => api.cancel(),
    wait,
    onInfo: (info) => {
      link.value = info
      if (info.phase === 'failed') problem.value = getReasonText(info.reason)
    },
    onStartError: (error) => {
      problem.value = error
    },
    onStalled: (error) => {
      link.value = undefined
      problem.value = error || t('deviceLink.stalled')
    },
  })

  async function start(call: () => Promise<Result<PhoneLink, string>>): Promise<void> {
    const started = ++generation
    link.value = undefined
    problem.value = ''
    isBusy.value = true
    try {
      await poll.start(call)
    } finally {
      if (started === generation) isBusy.value = false
    }
  }

  /** Passes the answer of the person to the question of the link. */
  async function answer(isApproved: boolean): Promise<void> {
    const phase = link.value?.phase
    if (isBusy.value || (phase !== 'confirmPeer' && phase !== 'confirmAccount')) return
    const started = generation
    isBusy.value = true
    const answered =
      phase === 'confirmPeer' ? await api.decide(isApproved) : await api.confirmJoin(isApproved)
    if (started !== generation) return
    isBusy.value = false
    if (!answered.ok) problem.value = answered.error
  }

  function stop(): Promise<void> {
    generation += 1
    link.value = undefined
    problem.value = ''
    isBusy.value = false
    return poll.stop()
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
