import { asFailure, asValue } from '@numen/plugin-sdk'
import { generateId } from '../../../api/identity'
import { createMarks } from '../../../lib/marks'
import type { BufferCardModel } from '../../../lib/tabs'
import type { Cards } from '../../../types'
import {
  applyTemplateIds,
  areCardModelsEqual,
  createBufferCardModel,
  createVaultTemplates,
  NO_CARD_MODEL,
  parseCardModel,
  serializeCardModel,
} from '../../lib/card-model/card-model'
import type { CardFileFormat } from '../file/cardFileFormat'

export const createCardModelFormat = (
  cards: Pick<Cards, 'readCardModel' | 'writeCardModel'>,
): CardFileFormat<BufferCardModel> => ({
  empty: NO_CARD_MODEL,
  parse: parseCardModel,
  serialize: serializeCardModel,
  file: {
    read: async (path) => {
      const answer = await cards.readCardModel(path)
      if (!answer.ok) return asFailure({ code: answer.error, bound: 0 })
      const { cardModel, at } = answer.value
      return asValue({
        content: createBufferCardModel(cardModel, generateId),
        title: cardModel.title,
        problems: cardModel.problems,
        at,
      })
    },
    write: async (path, cardModel, baseline) => {
      const answer = await cards.writeCardModel(
        path,
        {
          fields: cardModel.fields,
          preamble: cardModel.preamble,
          templates: createVaultTemplates(cardModel),
          tail: cardModel.tail,
        },
        baseline,
      )
      return answer.ok ? answer : asFailure({ code: answer.error, bound: 0 })
    },
  },
  isWritten: areCardModelsEqual,
  applyAdditions: (sent) => sent,
  applyScreenIds: applyTemplateIds,
  createMarks: (cardModel, problems) =>
    createMarks(
      problems,
      [],
      cardModel.templates.map((template) => template.id),
    ),
})
