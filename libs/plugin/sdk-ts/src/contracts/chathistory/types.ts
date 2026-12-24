/** A row in the archive, independent of the messages loaded for an open chat. */
export interface ChatSummary {
  readonly sourceRevision: number
  readonly chatId: string
  readonly title: string
  readonly createdAt: string
  readonly lastMessageAt: string
  readonly lastModifiedAt: string
}

export interface ChatQuery {
  readonly sort: 'lastMessageAt' | 'lastModifiedAt'
  readonly order: 'asc' | 'desc'
  readonly limit?: number
  readonly cursor?: string
}

export interface ChatPage {
  readonly chats: readonly ChatSummary[]
  readonly revision: number
  readonly nextCursor: string
}

/** A title match has no message ID and an empty excerpt. */
export interface ChatHit {
  readonly chatId: string
  readonly messageId?: string
  readonly title: string
  readonly excerpt: string
}

export interface ChatSearch {
  readonly query: string
  readonly chatId?: string
}

/** A page around a message, on one side of it, or at the end of the conversation. */
export type MessageQuery = {
  readonly chatId: string
  readonly limit?: number
} & (
  | { readonly messageId?: string; readonly beforeId?: never; readonly afterId?: never }
  | { readonly beforeId: string; readonly messageId?: never; readonly afterId?: never }
  | { readonly afterId: string; readonly messageId?: never; readonly beforeId?: never }
)

export type TurnOutcome = 'completed' | 'stopped' | 'interrupted' | 'failed'

export interface SavedMessage {
  readonly messageId: string
  readonly runId: string
  readonly parentId: string
  readonly sequence: number
  readonly isInterrupted: boolean
  readonly role: 'user' | 'assistant'
  readonly text: string
  readonly at?: string
  readonly status: 'pending' | TurnOutcome
  readonly agent: string
  readonly model: string
  readonly error: string
}

export interface MessagePage {
  readonly chat: ChatSummary
  readonly messages: readonly SavedMessage[]
  readonly hasEarlier: boolean
  readonly hasLater: boolean
  readonly revision: number
}

export interface TurnStart {
  readonly chatId: string
  readonly runId: string
  readonly questionId: string
  readonly answerId: string
  readonly parentId: string
  readonly text: string
  readonly agent: string
  readonly model: string
}

/** Only the first successful reservation grants permission to dispatch the question. */
export interface TurnReceipt {
  readonly isStarted: boolean
  readonly revision: number
  readonly chatId: string
  readonly runId: string
  readonly answerId: string
}

export interface TurnOutput {
  readonly chatId: string
  readonly runId: string
  readonly sequence: number
  readonly text: string
  readonly agent?: string
  readonly model?: string
}

export type TurnEnd = TurnOutput & {
  readonly status: TurnOutcome
  readonly error?: string
}

export interface HistoryError {
  readonly code: string
  readonly message: string
}

/** A single policy applies to every vault on the device. */
export type RetentionPolicy =
  | { readonly unit: 'forever'; readonly count: 0 }
  | { readonly unit: 'days' | 'months'; readonly count: number }

export interface RetentionPreview {
  readonly token: string
  readonly affectedCount: number
}
