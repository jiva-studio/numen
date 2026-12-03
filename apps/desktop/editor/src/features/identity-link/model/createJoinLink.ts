import { computed, ref, watch } from 'vue'
import { hasCamera } from '@numen/ui'
import type { LinkCalls } from '../lib/types'
import { WORDS as words } from '../words'
import { createLinkScan } from './createLinkScan'
import { createLinkSession } from './createLinkSession'
import type { JoinState } from './types'
import { useLinkActions } from './useLinkActions'

export interface JoinLinkOptions {
  getCalls: () => LinkCalls
  onLinked: () => void
  findCamera?: () => Promise<boolean>
  stallMs?: number
}

/**
 * The link of a new device to the identity, as the dialog of a new device draws it: the camera scans the
 * QR code of a device that has the account, and a machine without a camera pastes its link instead. It starts
 * when it is created and `dispose` cancels the link.
 */
export function createJoinLink(options: JoinLinkOptions) {
  const session = createLinkSession(options.getCalls, 'joiner', options.stallMs)
  const scan = createLinkScan(options.findCamera ?? hasCamera)
  const text = ref('')
  const actions = useLinkActions(session, 'joiner', { text })
  const { view } = actions
  const isPasting = computed(() => scan.phase.value === 'paste')
  const isRetrying = computed(() => session.problem.value !== '')
  const stopWatching = watch(
    () => session.link.value?.phase,
    (phase) => {
      if (phase === 'linked') options.onLinked()
    },
  )

  const state = computed<JoinState>(() => ({
    view: view.value,
    hint: getHint(),
    link: session.link.value,
    problem: session.problem.value,
    isBusy: session.isBusy.value,
    phase: scan.phase.value,
    attempt: scan.attempt.value,
    text: text.value,
    hasInput: view.value === 'scan' && text.value !== '',
    isPasting: isPasting.value,
    extra:
      view.value === 'scan' && scan.phase.value === 'camera'
        ? {
            label: isRetrying.value ? words.linkTryAgain : words.linkPasteInstead,
            isDisabled: session.isBusy.value,
          }
        : undefined,
  }))

  function getHint(): string {
    if (view.value !== 'scan') return ''
    return isPasting.value ? words.linkJoinPasteHint : words.linkJoinHint
  }

  function setText(next: string): void {
    text.value = next
  }

  function pressExtra(): void {
    if (!isRetrying.value) {
      scan.showPaste()
      return
    }
    session.problem.value = ''
    scan.restart()
  }

  function dispose(): void {
    stopWatching()
    scan.dispose()
    session.lifetime.dispose()
  }

  scan.open()

  return {
    state,
    setText,
    pressExtra,
    submit: actions.submit,
    decline: actions.decline,
    scan: actions.scan,
    setUnavailable: scan.setUnavailable,
    dispose,
  }
}

export type JoinLink = ReturnType<typeof createJoinLink>
