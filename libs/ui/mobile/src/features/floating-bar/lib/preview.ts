import type { TypedWord } from './typing'

/** A letter that fades in `delay` milliseconds after `createdAt`, or a text that is there and has no delay. */
export interface PreviewLetter {
  readonly id: number
  readonly text: string
  readonly createdAt: number
  readonly delay: number | undefined
}

/** A stretch of a dictated text: words that are there, a revised word, or a word still typed letter by letter. */
export interface PreviewPart {
  readonly key: string
  readonly id: number
  readonly letters: readonly PreviewLetter[]
  readonly isRevised: boolean
}

/** Joins the words that are there into one stretch each, and keeps every word that is animated apart. */
export function getPreviewParts(
  before: string,
  words: readonly TypedWord[],
): readonly PreviewPart[] {
  const parts: PreviewPart[] = []
  let text = before
  const endStretch = (key: string): void => {
    if (text) parts.push({ key, id: 0, letters: [createStill(text)], isRevised: false })
    text = ''
  }
  for (const word of words) {
    const isRevised = Number.isFinite(word.revisedAt)
    if (!isRevised && word.letters.length === 0) {
      text += word.text
      continue
    }
    endStretch(`before-${word.id}`)
    const letters = word.letters.map(({ id, text: letter, createdAt, startAt }) => ({
      id,
      text: letter,
      createdAt,
      delay: Number.isFinite(startAt) ? startAt - createdAt : undefined,
    }))
    parts.push({
      key: `word-${word.id}`,
      id: word.id,
      letters: letters.length > 0 ? letters : [createStill(word.text)],
      isRevised,
    })
  }
  endStretch('end')
  return parts
}

function createStill(text: string): PreviewLetter {
  return { id: 0, text, createdAt: 0, delay: undefined }
}
