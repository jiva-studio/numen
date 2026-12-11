import { onBeforeUnmount, shallowRef, watch } from 'vue'
import type { MessageWriter } from '@/shared/model/notices/messages'
import type { LinkCalls } from '../lib/types'
import { createHostLink, type HostLink } from './createHostLink'

/** The link of a new device while `isOpen` holds: made when it turns on, ended when it turns off or the view goes. */
export function useHostLink(
  getCalls: () => LinkCalls,
  isOpen: () => boolean,
  getWriteMessage: () => MessageWriter,
) {
  const host = shallowRef<HostLink | undefined>(undefined)

  function close(): void {
    host.value?.dispose()
    host.value = undefined
  }

  watch(
    isOpen,
    (isOn) => {
      if (!isOn) close()
      else
        host.value ??= createHostLink({
          getCalls,
          writeMessage: (...args) => getWriteMessage()(...args),
        })
    },
    { immediate: true },
  )
  onBeforeUnmount(close)

  return host
}
