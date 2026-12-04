/** What a person picks from in the composer, as plain values. */

export interface ReasoningLevelOption {
  readonly id: string
  readonly title: string
}

export interface AgentModelOption {
  readonly agentId: string
  readonly agentTitle: string
  readonly modelId: string
  readonly modelTitle: string
  readonly isAvailable: boolean
  readonly isDefault?: boolean
  readonly reasoningLevels?: readonly ReasoningLevelOption[]
  readonly defaultReasoning?: string
}

/**
 * What the composer offers and what is chosen in it. pendingAgentIds are the agents whose models are not listed
 * yet; failedAgentIds are the agents whose models could not be listed.
 */
export interface ComposerChoices {
  readonly options: readonly AgentModelOption[]
  readonly selectedAgentId: string
  readonly selectedModelId: string
  readonly reasoningLevels: readonly ReasoningLevelOption[]
  readonly selectedReasoningId: string
  readonly pendingAgentIds: readonly string[]
  readonly failedAgentIds: readonly string[]
}

export const NO_CHOICES: ComposerChoices = {
  options: [],
  selectedAgentId: '',
  selectedModelId: '',
  reasoningLevels: [],
  selectedReasoningId: '',
  pendingAgentIds: [],
  failedAgentIds: [],
}
