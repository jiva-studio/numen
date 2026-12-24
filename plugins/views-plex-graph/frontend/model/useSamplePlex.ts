import { computed, ref, watch } from 'vue'
import { convertNoteGraph } from '../lib/picture'
import { getSampleNoteGraph, SAMPLE_FOCUS } from '../lib/sample'
import type { PlexLook } from './plexLook'

/** The note the focus moves to, and back from, when the animation length changes. */
const NEXT_FOCUS = 'Herbs'

/** The sample plex around the note in focus. A change of the animation length moves the focus, which shows the new length. */
export function useSamplePlex(look: PlexLook) {
  const focus = ref(SAMPLE_FOCUS)
  const graph = computed(() =>
    convertNoteGraph(getSampleNoteGraph(focus.value), (path) => path, look.references.value),
  )
  const setFocus = (path: string): void => {
    focus.value = path
  }

  watch(look.animationLength, () =>
    setFocus(focus.value === SAMPLE_FOCUS ? NEXT_FOCUS : SAMPLE_FOCUS),
  )

  return { graph, setFocus }
}
