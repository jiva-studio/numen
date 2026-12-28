import { computed, ref, watch } from 'vue'
import { createEdgeLabel, buildEdgeKey } from '../../../lib/layout/edge'
import { getLines, type EdgeLine } from '../../../lib/layout/lines'
import { t } from '../../../lib/t'
import type { PlexFrame } from '../../../lib/layout/frame'
import type { Attention } from '../../model/useAttention'
import type { DrawnDrag, DrawnGesture } from './props'

/** Whether the note the pointer is over raises its lines, and the drags that hold them down. */
export interface EdgeRaising {
  readonly highlightLinks: boolean
  readonly gesture?: DrawnGesture | undefined
  readonly dragging?: DrawnDrag | undefined
}

/**
 * The edges of the frame as lines, and which of them are raised: the hovered one, and the ones
 * joining the attended note while the setting is on and nothing is dragged.
 *
 * The layers that draw the lines read `isRaised`, so a change of attention redraws those layers
 * and not the component that holds the lines.
 */
export function useEdgeLines(
  getFrame: () => PlexFrame,
  getRaising: () => EdgeRaising,
  uid: string,
  attention: Attention,
) {
  const isIdle = computed(
    () =>
      (getRaising().gesture?.from.value ?? null) === null &&
      (getRaising().dragging?.at.value ?? null) === null,
  )
  const getNodeToHighlight = () =>
    getRaising().highlightLinks && isIdle.value ? attention.node : null
  const lines = computed(() => getLines(getFrame().edges, uid))
  const overKey = ref<string | null>(null)

  watch(getFrame, (next) => {
    if (next.edges.some((edge) => buildEdgeKey(edge) === overKey.value)) return
    overKey.value = null
  })

  return {
    lines,
    isRaised: (line: EdgeLine) => {
      const attended = getNodeToHighlight()
      return (
        line.pair === overKey.value ||
        (attended !== null && (line.edge.from === attended || line.edge.to === attended))
      )
    },
    setOver: (pair: string | null) => {
      overKey.value = pair
    },
    getLabel: (line: EdgeLine): string =>
      createEdgeLabel(
        line.edge,
        (id) => getFrame().nodes.find((node) => node.id === id)?.title || t('node.untitled'),
      ),
  }
}

/** The lines of one layer of the drawing: the ones raised, and the ones at rest. */
export function useLayerLines(
  source: () => {
    readonly lines: readonly EdgeLine[]
    readonly isRaised: (line: EdgeLine) => boolean
  },
) {
  return {
    raised: computed(() => source().lines.filter(source().isRaised)),
    resting: computed(() => source().lines.filter((line) => !source().isRaised(line))),
  }
}
