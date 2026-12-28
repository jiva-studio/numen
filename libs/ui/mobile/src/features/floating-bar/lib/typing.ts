import { DICTATION_PACE, scheduleLetters, splitLetters, type Letter } from './letters'
import { isLongerWord, isSameWord, pairWords, splitWords } from './words'

/**
 * A word of a dictation as it is drawn. `letters` holds the letters of a word that is still typed, and is empty once
 * all of them are there. `revisedAt` is when the word replaced another one that was already there.
 */
export interface TypedWord {
  readonly id: number
  readonly text: string
  readonly letters: readonly Letter[]
  readonly revisedAt: number
}

/** The moment a new text arrives, and the source of ids for what it adds. */
interface Arrival {
  readonly now: number
  readonly createId: () => number
}

const NEVER = -Infinity

/** The words of a text that is there as a whole. */
export function createTypedWords(text: string, createId: () => number): readonly TypedWord[] {
  return splitWords(text).map((word) => createWord(word, createId))
}

/**
 * Changes the drawn words to those of a new text. A word that stays goes on as it is. New words after the last typed
 * letter are typed letter by letter, behind those that still wait. A word that changes while it is typed keeps the
 * letters it shares with its new form. A word that changes once it is there is marked as revised.
 */
export function typeText(
  previous: readonly TypedWord[],
  text: string,
  arrival: Arrival,
): readonly TypedWord[] {
  const { now } = arrival
  const drawn = previous.map((word) => settleWord(word, now))
  const next = splitWords(text)
  const pairs = pairWords(
    drawn.map((word) => word.text),
    next,
  )
  let hasTypedAfter = false
  const words = next.map(() => undefined as TypedWord | undefined)
  for (let index = next.length - 1; index >= 0; index--) {
    const word = drawn[pairs[index] ?? -1]
    words[index] = changeWord(word, next[index] ?? '', hasTypedAfter, arrival)
    hasTypedAfter ||= word !== undefined && isStarted(word, now)
  }
  return queueLetters(
    words.filter((word) => word !== undefined),
    now,
  )
}

/** The id and the end of the animation that ends last, or nothing when every word is there. */
export function getLastAnimation(
  words: readonly TypedWord[],
  now: number,
): { readonly id: number; readonly endAt: number } | undefined {
  const { letterFade, revisionFade } = DICTATION_PACE
  return words
    .flatMap((word) => [
      { id: word.id, endAt: word.revisedAt + revisionFade },
      ...word.letters.map(({ id, startAt }) => ({ id, endAt: startAt + letterFade })),
    ])
    .filter(({ endAt }) => endAt > now)
    .reduce<{ id: number; endAt: number } | undefined>(
      (last, one) => (last && last.endAt > one.endAt ? last : one),
      undefined,
    )
}

function createWord(text: string, createId: () => number): TypedWord {
  return { id: createId(), text, letters: [], revisedAt: NEVER }
}

function settleWord(word: TypedWord, now: number): TypedWord {
  const isTyped = word.letters.every(({ startAt }) => startAt + DICTATION_PACE.letterFade <= now)
  return isTyped && word.letters.length > 0 ? { ...word, letters: [] } : word
}

function isStarted(word: TypedWord, now: number): boolean {
  return word.letters.length === 0 || word.letters.some(({ startAt }) => startAt <= now)
}

function changeWord(
  word: TypedWord | undefined,
  text: string,
  hasTypedAfter: boolean,
  arrival: Arrival,
): TypedWord {
  if (!word) return hasTypedAfter ? reviseWord(word, text, arrival) : typeOn(word, text, arrival)
  if (word.text === text) return word
  const isTyping = word.letters.length > 0
  const isSame = isSameWord(word.text, text)
  if (!hasTypedAfter && (isTyping || (!isSame && isLongerWord(word.text, text)))) {
    return typeOn(word, text, arrival)
  }
  if (isTyping) return { ...word, text, letters: changeLetters(word, text, NEVER, arrival) }
  return isSame ? { ...word, text } : reviseWord(word, text, arrival)
}

function typeOn(word: TypedWord | undefined, text: string, arrival: Arrival): TypedWord {
  const typed = word ?? createWord('', arrival.createId)
  return { ...typed, text, letters: changeLetters(typed, text, Infinity, arrival) }
}

function reviseWord(word: TypedWord | undefined, text: string, arrival: Arrival): TypedWord {
  const { now, createId } = arrival
  if (word && word.revisedAt + DICTATION_PACE.revisionFade > now) {
    return { ...word, text, letters: [] }
  }
  return { ...createWord(text, createId), revisedAt: now }
}

/** The letters of the new form of a word: those it shares with the old form go on, the others start at `startAt`. */
function changeLetters(
  word: TypedWord,
  text: string,
  startAt: number,
  { now, createId }: Arrival,
): readonly Letter[] {
  const before = splitLetters(word.text)
  let isShared = true
  return splitLetters(text).map((letter, index) => {
    isShared &&= before[index]?.toLowerCase() === letter.toLowerCase()
    const kept = isShared ? word.letters[index] : undefined
    if (kept) return { ...kept, text: letter }
    return {
      id: createId(),
      text: letter,
      createdAt: now,
      startAt: isShared ? NEVER : startAt,
    }
  })
}

function queueLetters(words: readonly TypedWord[], now: number): readonly TypedWord[] {
  const starts = words.flatMap((word) => word.letters.map(({ startAt }) => startAt))
  const waiting = starts.filter((startAt) => startAt > now)
  const lastStart = Math.max(NEVER, ...starts.filter((startAt) => startAt <= now))
  const times = scheduleLetters(waiting, lastStart, now).values()
  return words.map((word) => {
    if (word.letters.every(({ startAt }) => startAt <= now)) return word
    const letters = word.letters.map((letter) =>
      letter.startAt > now ? { ...letter, startAt: times.next().value ?? now } : letter,
    )
    return { ...word, letters }
  })
}
