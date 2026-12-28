import { shallowRef } from 'vue'
import type { ScrollEdges } from '@/shared/ui/scroll-pane'

/** A text as it stands in the box of its field, in pixels. */
export interface TextLook {
  readonly text: string
  readonly scrollTop: number
  readonly edges: ScrollEdges
  readonly place: {
    readonly left: number
    readonly top: number
    readonly width: number
    readonly height: number
  }
}

/** The look of a text that was cleared, its distance from the lower edge of the box, and the height the box had. */
export interface ClearedText extends TextLook {
  readonly bottom: number
  readonly boxHeight: number
}

/** Keeps the look of a text that is cleared, for as long as it fades out and the box of its field shrinks. */
export function useClearedText(
  getBox: () => HTMLElement | null,
  getLook: () => TextLook | undefined,
) {
  const cleared = shallowRef<ClearedText | null>(null)

  function keepText(): void {
    const box = getBox()
    const look = getLook()
    if (!box || !look) return
    const bottom = box.clientHeight - look.place.top - look.place.height
    cleared.value = { ...look, bottom, boxHeight: box.offsetHeight }
  }

  function dropText(): void {
    cleared.value = null
  }

  return { cleared, keepText, dropText }
}
