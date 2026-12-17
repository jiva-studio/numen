/**
 * A stand-in for speech recognition on the phone screen: while a recording runs it writes one more word of a
 * fixed sentence into the message every 380 ms, after what the message held when the recording started.
 */
import { onBeforeUnmount, type Ref } from 'vue'

const SAID = 'Add buy tomato seeds to my seeds list for next year'.split(' ')

export function useListeningStandIn(message: Ref<string>) {
  let ticker: ReturnType<typeof setInterval> | undefined
  let before = ''
  let heard = 0

  const stop = (): void => {
    clearInterval(ticker)
    ticker = undefined
  }

  onBeforeUnmount(stop)

  return (step: 'start' | 'stop' | 'cancel'): void => {
    stop()
    if (step !== 'start') return
    before = message.value
    heard = 0
    ticker = setInterval(() => {
      heard = Math.min(heard + 1, SAID.length)
      message.value = [before, ...SAID.slice(0, heard)].join(' ').trim()
    }, 380)
  }
}
