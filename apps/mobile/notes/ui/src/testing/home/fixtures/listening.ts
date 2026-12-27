/**
 * A stand-in for speech recognition on the phone screen: while a recording runs it writes one more word of a
 * sentence into the message every 380 ms, after what the message held when the recording started.
 */
import { onBeforeUnmount, ref, shallowRef, type Ref } from 'vue'
import { browserTimer, type Timer } from '@numen/mobile-ui'

/** The sentence the stand-in writes into the message during a recording. */
export const HEARD =
  'Add to the launch checklist: Marco runs the load test on Thursday and Lena writes the guide'

/** The time between two words, in milliseconds. */
const WORD_INTERVAL = 380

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
    waitForWord()
  }

  return { listen, recognition, isRecording }
}
