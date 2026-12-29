import { onBeforeUnmount, type Ref } from 'vue'
import { getMonotonicNow } from '@/shared/api/clock'
import { useDelayedFlag } from '@/shared/model/useDelayedFlag'

/** The longest time between two panes, in milliseconds, for the second to go on with the ring of the first. */
const HANDOVER = 100

let ringGoneAt = Number.NEGATIVE_INFINITY

/**
 * Whether a loading pane draws its ring: once the delay has passed, so no ring flashes before what arrives within it,
 * and at once when the pane takes the place of one that drew a ring, which would go out and come back.
 */
export function useLoadingRing(getDelay: () => number): Readonly<Ref<boolean>> {
  const elapsed = getMonotonicNow() - ringGoneAt
  const isGoingOn = elapsed >= 0 && elapsed <= HANDOVER
  const isShown = useDelayedFlag(() => (isGoingOn ? 0 : getDelay()))
  onBeforeUnmount(() => {
    if (isShown.value) ringGoneAt = getMonotonicNow()
  })
  return isShown
}
