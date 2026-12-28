/**
 * The state of an open card model tab, which the tab hands the editor it draws.
 */
import type { Recomputed } from './recomputed'
import type { Half } from '../cards'
import type { BufferCardModel } from './cardModel'
import type { TabFileActions, TabFileData } from './tabFile'

interface CardModelDataState extends TabFileData {
  readonly cardModel: Recomputed<BufferCardModel>
}

interface CardModelFieldActions {
  addField(name: string): void
  renameField(field: string, name: string): void
  removeField(field: string): void
  moveField(field: string, target: string | null): void
}

interface CardModelTemplateActions {
  addTemplate(name: string): void
  renameTemplate(id: string, name: string): void
  removeTemplate(id: string): void
  moveTemplate(id: string, target: string | null): void
  writeTemplateHalf(id: string, half: Half, text: string): void
}

/** What one card model tab holds, in named parts. */
export interface CardModelTabState {
  readonly id: string
  readonly data: CardModelDataState
  readonly fields: CardModelFieldActions
  readonly templates: CardModelTemplateActions
  readonly file: TabFileActions
}
