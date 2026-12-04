import type { ComposerChoices, ComposerWords } from '../message-composer'
import type { Turn } from '../types'

/** `words` and `choices` are those of the composer; one left out takes its default. */
export interface AgentProps {
  turns: readonly Turn[]
  isAnswerPending?: boolean
  canSubmit?: boolean
  isDisabled?: boolean
  isAgentMissing?: boolean
  words?: Partial<ComposerWords>
  choices?: Partial<ComposerChoices>
}
