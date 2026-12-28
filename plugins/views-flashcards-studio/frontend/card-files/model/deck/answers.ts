import { t } from '../../../lib/t'
import { getFileName } from '@numen/plugin-sdk'
import type { CardsFailure, ErrorCode, DeckProblem } from '../../../types'

/** What the vault reported about one file the last time it was read or written. */
export interface VaultAnswer {
  readonly problems: readonly DeckProblem[]
  readonly reading: ErrorCode | null
  readonly writing: CardsFailure | null
  readonly bound: number
}

const NOTHING: VaultAnswer = { problems: [], reading: null, writing: null, bound: 0 }

const findFailureReason = (errorCode: CardsFailure | null, linked: number): string | null => {
  if (errorCode === 'deckTooLarge') return t('deck.tooLarge', { bytes: linked })
  if (errorCode === 'notADeck') return t('deck.notADeck')
  return null
}

const formatErrorMessage = (answer: VaultAnswer, hasError: boolean): string => {
  if (!hasError) return ''
  if (answer.reading !== null)
    return findFailureReason(answer.reading, answer.bound) ?? t('file.notRead')
  if (answer.writing !== null)
    return findFailureReason(answer.writing, answer.bound) ?? t('file.notSaved')
  return t('file.unreachable')
}

function moveEntry<T>(map: Map<string, T>, from: string, to: string): void {
  const value = map.get(from)
  if (value !== undefined) map.set(to, value)
  map.delete(from)
}

export interface ReadAnswer {
  readonly problems: readonly DeckProblem[]
  readonly error?: ErrorCode | null
  readonly bound: number
  readonly title: string | null
}

export interface WriteAnswer {
  readonly error?: CardsFailure | null
  readonly bound: number
}

/** The answers one window has, about the decks that window holds. */
export function createDeckAnswers() {
  const fileAnswers = new Map<string, VaultAnswer>()
  const titles = new Map<string, string>()

  const getAnswer = (path: string): VaultAnswer => fileAnswers.get(path) ?? NOTHING

  const recordRead = (path: string, answer: ReadAnswer): void => {
    fileAnswers.set(path, {
      problems: answer.problems,
      reading: answer.error ?? null,
      writing: null,
      bound: answer.bound,
    })
    if (answer.title !== null) titles.set(path, answer.title)
  }

  const recordWrite = (path: string, answer: WriteAnswer): void => {
    const currentAnswer = getAnswer(path)
    fileAnswers.set(path, {
      problems: currentAnswer.problems,
      reading: currentAnswer.reading,
      writing: answer.error ?? null,
      bound: answer.bound,
    })
  }

  const getProblems = (path: string): readonly DeckProblem[] => getAnswer(path).problems

  const getErrorMessage = (path: string, hasError: boolean): string =>
    formatErrorMessage(getAnswer(path), hasError)

  const getTitle = (path: string): string => titles.get(path) || getFileName(path)
  const setTitle = (path: string, title: string): void => {
    titles.set(path, title)
  }

  const forgetFile = (path: string): void => {
    fileAnswers.delete(path)
    titles.delete(path)
  }

  const moveFile = (from: string, to: string): void => {
    moveEntry(fileAnswers, from, to)
    moveEntry(titles, from, to)
  }

  return {
    recordRead,
    recordWrite,
    getProblems,
    getErrorMessage,
    getTitle,
    setTitle,
    forgetFile,
    moveFile,
  }
}
