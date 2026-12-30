/**
 * A stand-in for speech recognition on the phone screen: while a recording runs it writes one more word of a
 * sentence into the message every 380 ms, after what the message held when the recording started, and `getLevel`
 * reads the loudness of a voice, the same in every recording.
 */
import { onBeforeUnmount, ref, shallowRef, type Ref } from 'vue'
import { browserClock } from '@numen/ui'
import { browserTimer, type Timer } from '@numen/mobile-ui'

/** The sentence the stand-in writes into the message during a recording. */
export const HEARD =
  'Add to the launch checklist: Marco runs the load test on Thursday and Lena writes the guide'

/** The time between two words, in milliseconds. */
const WORD_INTERVAL = 380

/** The time between two levels, in milliseconds: the phone reports the loudness 12 times a second. */
const LEVEL_INTERVAL = 1000 / 12

/** The loudness of a voice, from 0 to 1, a word in each row: high on its syllables, low between them, then a pause. */
const LEVELS: readonly number[] = [
  [0.3, 0.95, 0.35, 0.1, 0, 0],
  [0.55, 0.2, 0, 0],
  [0.3, 1, 0.45, 0.1, 0.15, 0.7, 0.25, 0, 0],
  [0.5, 0.9, 0.3, 0, 0, 0, 0],
  [0.6, 0.2, 0.15, 0.85, 0.4, 0.1, 0, 0],
  [0.35, 1, 0.7, 0.2, 0, 0],
  [0.45, 0.15, 0, 0],
  [0.75, 0.3, 0.1, 0.55, 0.2, 0.1, 0.95, 0.4, 0, 0, 0, 0],
  [0.4, 0.8, 0.2, 0, 0],
  [0.6, 1, 0.45, 0.1, 0.15, 0.7, 0.3, 0, 0],
  [0.35, 0.1, 0, 0],
  [0.85, 0.35, 0.1, 0.15, 0.9, 0.5, 0.15, 0, 0, 0],
].flat()

export function useListeningStandIn(
  message: Ref<string>,
  sentence = HEARD,
  timer: Timer = browserTimer,
) {
  const words = sentence.split(' ')
  const recognition = shallowRef<{ draft: string; start: number }>()
  const isRecording = ref(false)
  let pending: number | undefined
  let before = ''
  let heard = 0
  let startedAt = 0

  const stop = (): void => {
    if (pending !== undefined) timer.stop(pending)
    pending = undefined
    isRecording.value = false
  }

  const waitForWord = (): void => {
    pending = timer.start(() => {
      heard += 1
      message.value = [before, ...words.slice(0, heard)].join(' ').trim()
      recognition.value = { draft: message.value, start: before.length }
      if (heard < words.length) waitForWord()
    }, WORD_INTERVAL)
  }

  onBeforeUnmount(stop)

  const listen = (step: 'start' | 'stop' | 'cancel'): void => {
    stop()
    if (step !== 'start') return
    isRecording.value = true
    before = message.value
    heard = 0
    startedAt = browserClock.now()
    waitForWord()
  }

  const getLevel = (): number => {
    if (!isRecording.value) return 0
    const index = Math.floor((browserClock.now() - startedAt) / LEVEL_INTERVAL)
    return LEVELS[index % LEVELS.length] ?? 0
  }

  return { listen, recognition, isRecording, getLevel }
}
