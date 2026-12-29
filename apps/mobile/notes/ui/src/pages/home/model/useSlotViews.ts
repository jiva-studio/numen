/** The views the plugins place in a slot the phone draws. */
import { onBeforeUnmount, shallowRef } from 'vue'
import type { SlotHost, SlotPlace, SlotView } from '@numen/plugin-sdk'

export function useSlotViews(slots: SlotHost | undefined, slot: SlotPlace) {
  const views = shallowRef<readonly SlotView[]>([])
  const watching = slots?.watchEntries(slot, (entries) => {
    views.value = entries.filter((one) => one.kind === 'view')
  })
  onBeforeUnmount(() => watching?.dispose())
  return views
}
