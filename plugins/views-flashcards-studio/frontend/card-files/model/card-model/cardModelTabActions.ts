/**
 * Field and template mutations for card model tabs.
 */
import type { Half } from '../../../lib/cards'
import type { BufferCardModel, CardModelTabState } from '../../../lib/tabs'
import { generateId } from '../../../api/identity'
import {
  addField,
  addTemplate,
  moveField,
  moveTemplate,
  removeField,
  removeTemplate,
  renameTemplate,
  writeTemplate,
} from '../../lib/card-model/card-model'

export interface CardModelTabActionDeps {
  readonly getCardModel: () => BufferCardModel
  readonly updateCardModel: (cardModel: BufferCardModel) => void
  readonly renameField: (field: string, name: string) => void
}

export function createCardModelTabActions(
  deps: CardModelTabActionDeps,
): Pick<CardModelTabState, 'fields' | 'templates'> {
  const { getCardModel, updateCardModel, renameField } = deps
  return {
    fields: {
      addField: (name) => updateCardModel(addField(getCardModel(), name)),
      renameField,
      removeField: (field) => updateCardModel(removeField(getCardModel(), field)),
      moveField: (field, target) => updateCardModel(moveField(getCardModel(), field, target)),
    },
    templates: {
      addTemplate: (name) => updateCardModel(addTemplate(getCardModel(), name, generateId)),
      renameTemplate: (template, name) =>
        updateCardModel(renameTemplate(getCardModel(), template, name)),
      removeTemplate: (template) => updateCardModel(removeTemplate(getCardModel(), template)),
      moveTemplate: (template, target) =>
        updateCardModel(moveTemplate(getCardModel(), template, target)),
      writeTemplateHalf: (template: string, half: Half, text: string) =>
        updateCardModel(writeTemplate(getCardModel(), template, half, text)),
    },
  }
}
