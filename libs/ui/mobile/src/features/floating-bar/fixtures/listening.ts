/**
 * A stand-in for speech recognition in the stories: while a recording runs it
 * writes one more word of a fixed sentence into the text every 380 ms, after
 * what the text held when the recording started.
 */
import { onBeforeUnmount, type Ref } from 'vue'

const SAID = 'Add buy tomato seeds to my seeds list for next year'.split(' ')

export function useListeningStandIn(text: Ref<string>, interimLength?: Ref<number>) {
  let ticker: ReturnType<typeof setInterval> | undefined
  let before = ''
  let heard = 0

  const stop = () => {
    clearInterval(ticker)
    ticker = undefined
    if (interimLength) interimLength.value = 0
  }

  onBeforeUnmount(stop)

  return (step: 'start' | 'stop' | 'cancel') => {
    stop()
    if (step !== 'start') return
    before = text.value
    heard = 0
    ticker = setInterval(() => {
      heard = Math.min(heard + 1, SAID.length)
      const spoken = SAID.slice(0, heard).join(' ')
      if (interimLength) interimLength.value = spoken.length
      text.value = [before, spoken].join(' ').trim()
    }, 380)
  }
}
