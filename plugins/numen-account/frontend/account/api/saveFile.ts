import { formatErrorMessage, ReportedError, type DialogHost } from '@numen/plugin-sdk'
import { t } from '../../lib/t'

/** Writes the text of a file to a place the person chooses; answers that file, or undefined when the person chose none. */
export type SaveFile = (name: string, content: string) => Promise<string | undefined>

/**
 * Saves the text in the file the person chooses in the save dialog of the machine, because the window cannot
 * start a download. It answers the file, and undefined when the person closed the dialog.
 */
export function createSaveFile(dialogs: DialogHost | undefined): SaveFile {
  return async (name, content) => {
    if (dialogs === undefined) throw new ReportedError(t('export.unavailable'))
    try {
      const saved = await dialogs.saveText({
        title: t('export.dialogTitle'),
        fileName: name,
        extension: '.json',
        content,
      })
      return saved?.path
    } catch (failure) {
      const reason = formatErrorMessage(failure)
      throw Object.assign(new ReportedError(t('export.failed', { reason })), { cause: failure })
    }
  }
}
