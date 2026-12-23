/**
 * A simulated voice for the stories of a dictation. While a recording runs it
 * speaks a fixed message of about 20 seconds with pauses: the loudness follows
 * the words, and the recognition writes each word a moment after it is spoken.
 * After a stop the final text arrives, whole and with its punctuation.
 */
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, type Ref } from 'vue'
import { getMonotonicNow } from '@numen/ui'
import type { DictationStatus } from '../ui/message-field'

type Stage = 'idle' | 'recording' | 'finishing'

/** What the voice begins with. A `stage` other than idle keeps the text as it is and only the loudness moves. */
export interface VoiceScene {
  readonly stage: Stage
  readonly text: string
  readonly error: string | null
}

interface SpokenWord {
  readonly text: string
  readonly from: number
  readonly to: number
}

const TICK = 40
const RECOGNITION_DELAY = 350
const FINISHING_TIME = 1100
const QUIET = 0.02

/** Each phrase, and the pause after it in milliseconds. */
const PHRASES: readonly (readonly [string, number])[] = [
  ['Add a note about the seeds for next spring.', 900],
  [
    'We need two rows of peas along the fence, carrots by the gate, and a whole bed of tomatoes.',
    1700,
  ],
  ['The tomatoes go into pots on the windowsill in the first week of March.', 700],
  [
    'Remind me to buy new soil before that, and ask Marta whether she still has the old watering can.',
    1400,
  ],
  ['Then link this note to the plan of the garden and to the list of last year.', 0],
]

const WORDS = createWords()
const LENGTH = (WORDS.at(-1)?.to ?? 0) + 2000

/** The text a field at its full height holds in the still stories. */
export const LONG_MESSAGE = WORDS.map(({ text }) => text).join(' ')

export function useSimulatedVoice(message: Ref<string>, scene: VoiceScene) {
  const stage = ref<Stage>(scene.stage)
  const level = ref(0)
  const recognition = shallowRef<{ draft: string; start: number }>()
  const isStill = scene.stage !== 'idle'
  let ticker: ReturnType<typeof setInterval> | undefined
  let ending: ReturnType<typeof setTimeout> | undefined
  let startedAt = 0
  let before = ''

  const write = (heard: string) => {
    const draft = [before, heard].filter(Boolean).join(' ')
    recognition.value = { draft, start: before.length }
    message.value = draft
  }

  const listen = () => {
    startedAt = getMonotonicNow()
    ticker = setInterval(() => {
      const time = getMonotonicNow() - startedAt
      level.value = getLevel(isStill ? time % LENGTH : time)
      if (!isStill) write(getRecognizedText(time - RECOGNITION_DELAY))
    }, TICK)
  }

  const stop = () => {
    clearInterval(ticker)
    clearTimeout(ending)
    level.value = 0
  }

  const finish = () => {
    const time = getMonotonicNow() - startedAt
    stop()
    stage.value = 'finishing'
    ending = setTimeout(() => {
      if (!isStill) write(getSpokenText(time))
      stage.value = 'idle'
    }, FINISHING_TIME)
  }

  onMounted(() => {
    if (scene.text) write(scene.text)
    if (stage.value === 'recording') listen()
  })
  onBeforeUnmount(stop)

  const status = computed<DictationStatus>(() => ({
    error: scene.error,
    isRecording: stage.value === 'recording',
    isFinishing: stage.value === 'finishing',
    level: level.value,
    ...(recognition.value && { recognition: recognition.value }),
  }))

  const record = (step: 'start' | 'stop' | 'cancel') => {
    if (step === 'stop') finish()
    if (step !== 'start') return
    before = message.value.trim()
    stage.value = 'recording'
    listen()
  }

  return { status, record }
}

function createWords(): readonly SpokenWord[] {
  let time = 700
  return PHRASES.flatMap(([phrase, pause]) => {
    const words = phrase.split(' ').map((text) => {
      const from = time
      time += 90 + text.length * 32
      return { text, from, to: time }
    })
    time += pause
    return words
  })
}

function getSpokenText(time: number): string {
  return WORDS.filter(({ from }) => from < time)
    .map(({ text }) => text)
    .join(' ')
}

/** The words recognized so far: the last one has no punctuation until the phrase goes on or a pause follows it. */
function getRecognizedText(time: number): string {
  const text = getSpokenText(time)
  const last = WORDS.filter(({ from }) => from < time).at(-1)
  return last && time < last.to + 300 ? text.replace(/[.,]$/u, '') : text
}

function getLevel(time: number): number {
  const word = WORDS.find(({ from, to }) => time >= from && time < to)
  if (!word) return QUIET
  const part = (time - word.from) / (word.to - word.from)
  const loudness =
    0.45 + 0.4 * Math.abs(Math.sin(word.from * 0.0137)) + 0.15 * Math.sin(time * 0.05)
  return Math.max(QUIET, loudness * Math.sin(Math.PI * Math.min(1, part + 0.12)) ** 0.7)
}
