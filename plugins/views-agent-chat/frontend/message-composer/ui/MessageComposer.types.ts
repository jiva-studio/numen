import type { ComposerChoices } from '../model/options'
import type { ComposerWords } from '../model/words'

/** A word or a choice left out takes its default. */
export interface MessageComposerProps {
  isAnswerPending?: boolean
  canSubmit?: boolean
  isDisabled?: boolean
  isAgentMissing?: boolean
  words?: Partial<ComposerWords>
  choices?: Partial<ComposerChoices>
}
