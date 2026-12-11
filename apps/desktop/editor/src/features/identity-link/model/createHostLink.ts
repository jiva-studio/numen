import { computed, ref } from 'vue'
import type { MessageWriter } from '@/shared/model/notices/messages'
import type { LinkCalls } from '../lib/types'
import { WORDS as words } from '../words'
import { createLinkSession } from './createLinkSession'
import type { HostState } from './types'
import { useCopyText } from '@/shared/model/useCopyText'
import { useLinkActions } from './useLinkActions'

export interface HostLinkOptions {
  getCalls: () => LinkCalls
  writeMessage: MessageWriter
  stallMs?: number
}

/**
 * The link of a device that has the account, as its dialog draws it: its QR code at once for the new device to
 * scan, and the name and fingerprint of the new device to approve. It starts when it is created and `dispose`
 * cancels the link.
 */
export function createHostLink(options: HostLinkOptions) {
  const session = createLinkSession(options.getCalls, 'host', options.stallMs)
  const actions = useLinkActions(session, 'host', { text: ref('') })
  const { view } = actions
  const { isCopied, copy } = useCopyText(
    () => session.link.value?.qrText ?? '',
    options.writeMessage,
  )

  const state = computed<HostState>(() => ({
    view: view.value,
    link: session.link.value,
    problem: session.problem.value,
    isBusy: session.isBusy.value,
    extra:
      view.value === 'qr' || view.value === 'preparing'
        ? {
            label: isCopied.value ? words.linkCopied : words.linkCopy,
            isDisabled: (session.link.value?.qrText ?? '') === '',
          }
        : undefined,
  }))

  session.lifetime.open()

  return {
    state,
    submit: actions.submit,
    decline: actions.decline,
    copy,
    dispose: session.lifetime.dispose,
  }
}

export type HostLink = ReturnType<typeof createHostLink>
