import type { Result } from '@numen/result'

/** The largest parts of feedback the service takes, in bytes of UTF-8. */
export const FEEDBACK_LIMITS = {
  conversation: 192 * 1024,
  passage: 24 * 1024,
  comment: 4 * 1024,
  label: 128,
} as const

export type FeedbackRating = 'up' | 'down'

/** A conversation as text. `isTrimmed` is true when its oldest messages did not fit. */
export interface Conversation {
  readonly text: string
  readonly isTrimmed: boolean
}

/**
 * What the person gives feedback on. `topic` names the part of the app, and `onSent` is called once the feedback is
 * stored.
 */
export interface FeedbackDraft {
  readonly topic: string
  readonly rating: FeedbackRating
  readonly question: string
  readonly reply: string
  readonly model: string
  readonly readConversation: (maxBytes: number) => Promise<Result<Conversation, string>>
  readonly onSent: () => void
}

/** One item of feedback. `id` is the same on every retry, and `conversation` is there only when the person added it. */
export interface FeedbackItem {
  readonly id: string
  readonly topic: string
  readonly rating: FeedbackRating
  readonly comment: string
  readonly question: string
  readonly reply: string
  readonly model: string
  readonly conversation?: string | undefined
}

/** The phone the feedback comes from, which every item is sent with. */
export interface FeedbackDevice {
  readonly platform: string
  readonly appVersion: string
}

export interface FeedbackApi {
  readonly device: FeedbackDevice
  /** Stores the item, or resolves to the sentence that says why it could not. */
  send(item: FeedbackItem): Promise<Result<undefined, string>>
}
