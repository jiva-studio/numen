import type { ComposerChoices } from '../model/options'

/**
 * The words the composer shows. `noAgent` names the model control where no agent can answer, and `noAgentMessage`
 * with `openSettings` stand in place of the field there; `loading` and `failed` are the rows of an agent whose models
 * are being listed or could not be.
 */
export interface ComposerWords {
  readonly placeholder: string
  readonly send: string
  readonly stop: string
  readonly reasoning: string
  readonly noAgent: string
  readonly noAgentMessage: string
  readonly openSettings: string
  readonly loading: string
  readonly failed: string
}

/** A word or a choice left out takes its default. */
export interface MessageComposerProps {
  isAnswerPending?: boolean
  canSubmit?: boolean
  isDisabled?: boolean
  isAgentMissing?: boolean
  words?: Partial<ComposerWords>
  choices?: Partial<ComposerChoices>
}
