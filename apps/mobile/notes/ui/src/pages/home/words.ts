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
  markdown: 'Markdown of the note',
  absent: 'Not downloaded',
  removeDownload: 'Remove download',
  absentMeta: 'not downloaded',
  downloading: 'downloading',
  noMatch: 'No matches',
  createNote: 'Create note',
  newNote: 'New note',
  asParent: 'Parent',
  asChild: 'Child',
  asJump: 'Jump',
  noFiles: 'No files yet',
  results: 'Results',
  dismiss: 'Dismiss',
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
      openLabel: 'Ask Numen; hold to talk',
      sendLabel: 'Send to Numen; hold to talk',
      talkLabel: 'Hold to talk',
      closeLabel: 'Close',
      cancelLabel: 'Cancel recording',
    },
  }
}
