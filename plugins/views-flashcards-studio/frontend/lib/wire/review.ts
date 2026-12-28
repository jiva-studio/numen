/** The JSON messages of the review of this plugin: what is due, review sessions, review days and the notes around a deck. */
import type { StopReason } from '../stop'
import type { ErrorCode } from './notes'

/** Rating is how well a card was recalled. */
export const Rating = {
  UNSPECIFIED: '',
  AGAIN: 'again',
  HARD: 'hard',
  GOOD: 'good',
  EASY: 'easy',
} as const
export type Rating = (typeof Rating)[keyof typeof Rating]

/** VaultCardsDue is what one vault has due for review. Unread is the key of the sentence that says why the vault could not be counted. */
interface VaultCardsDue {
  id: string
  name: string
  path: string
  reviewCards: number
  due: number
  new: number
  decks: DeckCardsDue[]
  presets: PresetCardsDue[]
  unread: string
  isIndexing: boolean
}

interface DeckCardsDue {
  deck: string
  reviewCards: number
  due: number
  new: number
  reviewed: number
  learned: number
  unbegun: number
}

/** PresetCardsDue is the review count of the decks of one preset and what the current day has used. */
interface PresetCardsDue {
  preset: string
  title: string
  decks: number
  cards: number
  pendingReviews: number
  pendingNew: number
  reviewed: number
  durationMs: number
  reviewedNew: number
  reviewedReviews: number
  new: number
  reviews: number
  minutes: number
  closesNew: string
  closesReviews: string
  closesMinutes: string
  closesBacklog: string
  stopsOn: StopReason
}

/** Intervals is the interval in seconds that each rating would give a card. */
interface Intervals {
  again: number
  hard: number
  good: number
  easy: number
}

/** SessionCard is one card of a review session, laid out for one template. */
interface SessionCard {
  deck: string
  section: string
  cardId: string
  template: string
  heading: string
  front: string
  back: string
  isNew: boolean
  due: string
  intervals?: Intervals
}

export type WatchCardsDueRequest = Record<string, never>

export interface WatchCardsDueResponse {
  vaults: VaultCardsDue[]
  day: string
  counted?: VaultCardsDue
}

export interface StartSessionRequest {
  vault?: string
  deck?: string
  preset?: string
}

export interface StartSessionResponse {
  run: string
  cards: SessionCard[]
  unwritten: string[]
  skipped: number
}

export interface RecordReviewRequest {
  vault?: string
  run?: string
  cardId?: string
  template?: string
  rating?: Rating
  durationMs?: number
}

export interface RecordReviewResponse {
  answer: string
}

export interface UndoReviewRequest {
  vault?: string
  run?: string
  answer?: string
}

export type UndoReviewResponse = Record<string, never>

export interface ListReviewDaysRequest {
  vault?: string
  from?: string
  to?: string
}

export interface ListReviewDaysResponse {
  days: ReviewDay[]
  due: ReviewDay[]
  streak: number
  reviewed: number
}

/** ReviewDay is the review counts of one day. Tested and Recalled count the cards whose retention was measured. */
interface ReviewDay {
  day: string
  reviewed: number
  again: number
  hard: number
  good: number
  easy: number
  tested: number
  recalled: number
}

export interface GetDeckNeighborhoodRequest {
  vault?: string
  deck?: string
}

export interface GetDeckNeighborhoodResponse {
  notes: DeckNeighbor[]
  unread: number
}

/** DeckNeighbor is a note a deck links to or is linked from. Address is the link target as the deck spells it. */
interface DeckNeighbor {
  address: string
  path: string
  title: string
  body: string
  label: string
  isPointedAt: boolean
  isAmbiguous: boolean
  error?: ErrorCode
}

export type WatchReloadsRequest = Record<string, never>

export interface WatchReloadsResponse {
  reload: boolean
}
