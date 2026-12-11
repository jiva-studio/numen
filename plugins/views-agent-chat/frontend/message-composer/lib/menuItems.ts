/**
 * Pure transformation of agent model options into searchable list items.
 */
import type { ListItem } from '@numen/ui'

interface ModelMenuOption {
  readonly agentId: string
  readonly agentTitle: string
  readonly modelId: string
  readonly modelTitle: string
  readonly isAvailable: boolean
}

interface ModelMenuInput {
  readonly options: readonly ModelMenuOption[]
  readonly pendingAgentIds: readonly string[]
  readonly failedAgentIds: readonly string[]
  readonly loadingLabel: string
  readonly failedLabel: string
}

/**
 * Builds the list items for the model selector. An agent still being asked, or one that could not
 * list its models, stands as one disabled row under its name.
 */
export function buildModelMenuItems(input: ModelMenuInput): ListItem[] {
  const placed = new Set<string>()
  return input.options.flatMap((one) => {
    const isFailed = input.failedAgentIds.includes(one.agentId)
    if (!isFailed && !input.pendingAgentIds.includes(one.agentId)) {
      return [
        {
          id: `${one.agentId}:${one.modelId}`,
          text: one.modelTitle,
          group: one.agentTitle,
          isDisabled: !one.isAvailable,
        },
      ]
    }
    if (placed.has(one.agentId)) return []
    placed.add(one.agentId)
    const id = `${one.agentId}:${isFailed ? 'failed' : 'loading'}`
    const text = isFailed ? input.failedLabel : input.loadingLabel
    return [{ id, text, group: one.agentTitle, isDisabled: true }]
  })
}
