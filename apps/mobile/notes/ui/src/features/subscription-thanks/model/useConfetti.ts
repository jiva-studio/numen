import { nextTick, onBeforeUnmount, onMounted, shallowRef, type Ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import { createConfetti, type ConfettiFlight, type ConfettiPiece } from '../lib/confetti'

/**
 * The pieces of confetti that fly over `layer` once after the mount, drawn by the caller as `elements` in the same
 * order. They are gone when the last one landed. A layer without a size, as one that is not displayed, has none.
 */
export function useConfetti(
  layer: Readonly<Ref<HTMLElement | null>>,
  elements: Readonly<Ref<readonly HTMLElement[] | null>>,
  { flight, seed }: { readonly flight: ConfettiFlight; readonly seed: number },
) {
  const pieces = shallowRef<readonly ConfettiPiece[]>([])
  let flights: readonly Animation[] = []

  async function throwPieces(): Promise<void> {
    const box = { width: layer.value?.clientWidth ?? 0, height: layer.value?.clientHeight ?? 0 }
    if (box.width === 0) return
    pieces.value = createConfetti(flight, box, seed)
    await nextTick()
    flights = pieces.value.flatMap(({ transforms, delay, duration }, index) => {
      const element = elements.value?.[index]
      return element ? [element.animate({ transform: [...transforms] }, { delay, duration, fill: 'both' })] : []
    })
    const landed = await Promise.allSettled(flights.map((one) => one.finished))
    if (landed.every((one) => one.status === 'fulfilled')) pieces.value = []
  }

  onMounted(() => runInBackground(throwPieces(), reportFailure))
  onBeforeUnmount(() => {
    for (const one of flights) one.cancel()
  })

  return { pieces }
}
