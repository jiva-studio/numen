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

export const NO_AGENT_INSTALLED = 'No agent installed'

export const COMPOSER_WORDS: ComposerWords = {
  placeholder: 'Write a message',
  send: 'Send',
  stop: 'Stop',
  reasoning: 'Reasoning',
  noAgent: 'No agent',
  noAgentMessage: 'No agent is set up.',
  openSettings: 'Open settings',
  loading: 'Loading…',
  failed: 'Could not list models',
}
