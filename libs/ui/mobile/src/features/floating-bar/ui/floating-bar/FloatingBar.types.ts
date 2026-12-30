import type { Keyboard } from '@/shared/api/keyboard'
import type { Timer } from '@/shared/api/timer'
import type { BarAvatar, BarView } from '../../types'
import type { AgentLock } from '../../lib/agent'
import type { DictationStatus, MessageFieldWords } from '../message-field'

/** The words of a floating bar: the name of its capsule, its search and its message field. */
export interface FloatingBarWords {
  readonly views: string
  readonly search: string
  readonly closeSearch: string
  readonly searchPlaceholder: string
  readonly searchEnterKey?: 'search' | 'done'
  readonly message: MessageFieldWords
}

/** What a floating bar is drawn from. */
export interface FloatingBarProps {
  readonly views: readonly BarView[]
  readonly avatar: BarAvatar
  readonly words: FloatingBarWords
  readonly hasPage?: boolean
  readonly isPinned?: boolean
  readonly agentLock?: AgentLock
  readonly device?: {
    readonly timer?: Timer
    readonly keyboard?: Keyboard
    readonly dictation?: DictationStatus
  }
}
