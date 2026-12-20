/**
 * What the commands over files and folders say: the text of their rows, and the answers they report.
 */
// Stryker disable StringLiteral: interface copy that code never compares
import { WORDS } from '@/shared/ui/words'

export const FILE_WORDS = {
  newFolder: WORDS.newFolder,
  readDocument: WORDS.readDocument,
  untitledFolder: 'New folder',
  errors: WORDS.errors,
  alreadyExists: WORDS.alreadyExists,
  download: WORDS.downloadFile,
  dropDownload: WORDS.dropDownload,
  unanswered: WORDS.unanswered,
}
