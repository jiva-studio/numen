/** The names Numen Sync gives the conflict copies of a note. */
import { escapeRegExp } from './rules.js'

/** Whether the file is a conflict copy of the note: "Title (conflict 2026-11-23).md", with a number after the date once that name is taken. */
export const isConflictCopy = (filePath: string, title: string): boolean =>
  new RegExp(`^${escapeRegExp(title)} \\(conflict \\d{4}-\\d{2}-\\d{2}(?: \\d+)?\\)\\.md$`).test(filePath)
