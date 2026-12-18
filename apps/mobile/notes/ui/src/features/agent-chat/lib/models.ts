import type { Hue, SheetSection } from '@numen/mobile-ui'
import type { AgentModel } from './chat'

const HUES: readonly Hue[] = [1, 2, 3, 4, 5, 6, 7, 8]

/** The id a model is offered under in the sheet: its connection and its value. */
export const getModelId = (model: AgentModel): string => `${model.connectionId}/${model.value}`

/** The models the sheet offers in one list, the one in use marked. */
export function getModelSections(
  models: readonly AgentModel[],
  inUse: AgentModel | null,
  title: string,
): readonly SheetSection[] {
  const current = inUse ? getModelId(inUse) : ''
  const choices = models.map((model, at) => ({
    id: getModelId(model),
    name: model.title,
    initial: [...model.title][0]?.toUpperCase() ?? '',
    hue: HUES[at % HUES.length] ?? 1,
    isCurrent: getModelId(model) === current,
  }))
  return [{ id: 'models', title, choices }]
}
