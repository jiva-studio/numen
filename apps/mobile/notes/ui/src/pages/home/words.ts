import type { FloatingBarWords } from '@numen/mobile-ui'

/** The words of the home screen. */
export const WORDS = {
  plex: 'Plex',
  notes: 'Notes',
  chats: 'Chats',
  views: 'Views',
  page: 'Page',
  recent: 'Recent',
  back: 'Back',
  edit: 'Edit',
  done: 'Done',
  noEditor: 'The note editor is not loaded',
  absent: 'Not downloaded',
  removeDownload: 'Remove download',
  absentMeta: 'not downloaded',
  downloading: 'downloading',
  noMatch: 'No matches',
  emptyTitle: 'No notes in this vault',
  emptyHint: 'Create a note to see it here.',
  emptyCreate: 'Create note',
  results: 'Results',
  searchSources: 'Search sources',
  allSources: 'All',
  files: 'Files',
  switchVault: 'switch vault',
} as const

/** The search and its placeholder name the vault. */
export function getBarWords(vault: string): FloatingBarWords {
  return {
    views: WORDS.views,
    search: `Search ${vault}`,
    closeSearch: 'Close search',
    searchPlaceholder: `Search ${vault}`,
    message: {
      fieldLabel: 'Message to Numen',
      placeholder: 'Ask Numen',
      listening: 'Listening…',
      openLabel: 'Ask Numen',
      sendLabel: 'Send to Numen',
      talkLabel: 'Start dictation',
      stopLabel: 'Stop dictation',
      clearLabel: 'Clear',
    },
  }
}

/** What did not work on the home screen, as the title of a failed action, and the reason only the phone knows. */
export const FAILURE_WORDS = {
  notOpened: (title: string): string => `${title} not opened`,
  noApp: 'no app on this phone opens this file',
  notDownloaded: (title: string): string => `${title} not downloaded`,
  downloadNotRemoved: (title: string): string => `Download of ${title} not removed`,
  filesNotListed: 'Files not listed',
  firstNoteNotOpened: 'First note not opened',
  searchFailed: 'Search failed',
} as const
