import type { Ref } from 'vue'
import type { MessageWriter } from '@numen/plugin-sdk'
import { getErrorWords } from '../../../lib/wire/errors'
import { t } from '../../../lib/t'
import type { Cards } from '../../../types'

/** The card model whose field is renamed. */
interface RenamedFile {
  readonly version: Ref<string>
  getPath(): string
  flush(): Promise<void>
}

export interface RenameFieldDeps {
  readonly cards: Pick<Cards, 'renameField'>
  readonly file: RenamedFile
  readonly writeMessage: MessageWriter
}

/**
 * Renames a field in the card model and in the decks that use it. The vault renames it in the file on
 * disk, so the edits the tab holds are written first.
 */
export async function renameField(
  field: { readonly from: string; readonly to: string },
  { cards, file, writeMessage }: RenameFieldDeps,
): Promise<void> {
  await file.flush()
  if (field.to === '' || field.to === field.from) return
  const answer = await cards.renameField(file.getPath(), field, file.version.value || null)
  if (!answer.ok) {
    writeMessage(
      answer.error === 'changed' ? t('cardModel.notRenamed') : getErrorWords(answer.error),
      'error',
    )
    return
  }
  const { cards: cardCount, decks, notWritten, at } = answer.value
  file.version.value = at
  if (cardCount > 0) writeMessage(t('cardModel.renamed', { cards: cardCount, decks: decks.length }))
  if (notWritten.length > 0) {
    const paths = notWritten.map((one) => one.path).join(', ')
    writeMessage(t('cardModel.notWritten', { paths }), 'error')
  }
}
