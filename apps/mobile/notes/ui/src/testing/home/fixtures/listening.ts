/**
 * A stand-in for speech recognition on the phone screen: while a recording runs it writes one more word of a
 * sentence into the message every 380 ms, after what the message held when the recording started.
 */
import { onBeforeUnmount, shallowRef, type Ref } from 'vue'

/** The sentence the stand-in writes into the message during a recording. */
export const HEARD =
  'Add to the launch checklist: Marco runs the load test on Thursday and Lena writes the guide'

export function useListeningStandIn(message: Ref<string>, sentence = HEARD) {
  const words = sentence.split(' ')
  const recognition = shallowRef<{ draft: string; start: number }>()
  let ticker: ReturnType<typeof setInterval> | undefined
  let before = ''
  let heard = 0

  const stop = (): void => {
    clearInterval(ticker)
    ticker = undefined
  }

  onBeforeUnmount(stop)

  const listen = (step: 'start' | 'stop' | 'cancel'): void => {
    stop()
    if (step !== 'start') return
    before = message.value
    heard = 0
    ticker = setInterval(() => {
      heard = Math.min(heard + 1, words.length)
      message.value = [before, ...words.slice(0, heard)].join(' ').trim()
      recognition.value = { draft: message.value, start: before.length }
    }, 380)
  }

  return { listen, recognition }
}
