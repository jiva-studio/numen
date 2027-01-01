import { computed, ref, watch } from 'vue'
import type { LinkCalls } from '../lib/types'
import { t } from '@/shared/lib/t'
import { createLinkScan } from './createLinkScan'
import { createLinkSession } from './createLinkSession'
import type { JoinState } from './types'
import { useLinkActions } from './useLinkActions'

export interface JoinLinkOptions {
  getCalls: () => LinkCalls
  onLinked: () => void
  stallMs?: number
}

/**
 * The link of a new device to the identity, as the dialog of a new device draws it: the camera scans the
 * QR code of a device that has the account, and the person who chooses to paste its link pastes it instead. It
 * starts when it is created and `dispose` cancels the link.
 */
export function createJoinLink(options: JoinLinkOptions) {
  const session = createLinkSession(options.getCalls, 'joiner', options.stallMs)
  const scan = createLinkScan()
  const text = ref('')
  const actions = useLinkActions(session, 'joiner', { text })
  const { view } = actions
  const isPasting = computed(() => scan.phase.value === 'paste')
  const isRetrying = computed(() => session.problem.message !== '')
  const isInvalidText = computed(() => session.problem.invalidText !== undefined)
  const problem = computed(() => {
    if (isPasting.value && isInvalidText.value && session.problem.invalidText !== text.value) return ''
    return session.problem.message
  })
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
    problem: problem.value,
    isInvalidText: isInvalidText.value,
    isBusy: session.isBusy.value,
    phase: scan.phase.value,
    attempt: scan.attempt.value,
    text: text.value,
    hasInput: view.value === 'scan' && text.value !== '',
    isPasting: isPasting.value,
    extra:
      view.value === 'scan' && !isPasting.value
        ? {
            label: isRetrying.value ? t('common.tryAgain') : t('link.paste'),
            isDisabled: session.isBusy.value,
          }
        : undefined,
  }))

  function getHint(): string {
    if (view.value !== 'scan') return ''
    return isPasting.value ? t('link.pasteHint') : t('link.scanHint')
  }

  function setText(next: string): void {
    text.value = next
    session.problem.message = ''
    session.problem.invalidText = undefined
  }

  function pressExtra(): void {
    if (!isRetrying.value) {
      scan.showPaste()
      return
    }
    session.problem.message = ''
    session.problem.invalidText = undefined
    scan.restart()
  }

  function dispose(): void {
    stopWatching()
    session.lifetime.dispose()
  }

  return {
    state,
    setText,
    pressExtra,
    submit: actions.submit,
    decline: actions.decline,
    scan: actions.scan,
    dispose,
  }
}

export type JoinLink = ReturnType<typeof createJoinLink>
