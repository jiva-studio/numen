/**
 * The tabs of the card models: a card model edited as its fields and templates.
 */
import type { Component } from 'vue'
import { LayoutTemplate } from '@lucide/vue'
import { formatErrorMessage, type BufferHost, type MessageWriter } from '@numen/plugin-sdk'
import { t } from '../../../lib/t'
import type { Cards } from '../../../types'
import type { BufferCardModel, CardModelTabState } from '../../../lib/tabs'
import { openCardFile, type CardFile } from '../file/cardFile'
import { createCardFileKind } from '../file/cardFileKind'
import { createCardModelFormat } from './cardModelFormat'
import { createCardModelTabActions } from './cardModelTabActions'
import { renameField } from './renameField'

/** The word card model tabs are filed under. */
export const CARD_MODEL = 'card-model'

/** What the card model tabs of a window are made from. */
export interface CardModelTabsOptions {
  readonly buffers: BufferHost
  readonly writeMessage?: MessageWriter | undefined
  readonly component: Component
}

function createCardModelTabState(
  id: string,
  file: CardFile<BufferCardModel>,
  onRenameField: (field: string, name: string) => void,
): CardModelTabState {
  const { buffer, isRead, title, content, marks, errorMessage } = file.data
  const { fields, templates } = createCardModelTabActions({
    getCardModel: () => content.value,
    updateCardModel: file.edit,
    renameField: onRenameField,
  })
  return {
    id,
    data: { buffer, isRead, title, cardModel: content, marks, errorMessage },
    fields,
    templates,
    file: file.actions,
  }
}

export function createCardModelTabs(cards: Cards, options: CardModelTabsOptions) {
  // Messages are dropped when the caller supplies no writer.
  const { buffers, writeMessage = () => undefined, component } = options
  const format = createCardModelFormat(cards)

  const openTab = (path: string, id: string): CardModelTabState => {
    const file = openCardFile(path, { buffers, format })
    const { version, data, actions } = file
    const renamed = { version, getPath: () => data.buffer.value.path, flush: actions.flush }
    return createCardModelTabState(id, file, (from, to) => {
      renameField({ from, to }, { cards, file: renamed, writeMessage }).catch((error: unknown) =>
        writeMessage(formatErrorMessage(error), 'error'),
      )
    })
  }

  const { kind } = createCardFileKind<CardModelTabState>({
    kind: CARD_MODEL,
    icon: LayoutTemplate,
    component,
    openTab,
    createFile: (folder, name) => cards.createCardModel(name, folder, [t('cardModel.newField')]),
  })
  return { kind }
}
