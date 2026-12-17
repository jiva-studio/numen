import type { FloatingBarWords } from '@numen/mobile-ui'

/** The words of the home screen. */
export const WORDS = {
  plex: 'Plex',
  notes: 'Notes',
  chats: 'Chats',
  views: 'Views',
  page: 'Page',
  note: 'Note',
  chat: 'Chat',
  recent: 'Recent',
  back: 'Back',
  edit: 'Edit',
  done: 'Done',
  markdown: 'Markdown of the note',
  absent: 'Not downloaded',
  absentMeta: 'not downloaded',
  noMatch: 'Nothing matches',
  results: 'Results',
  openChat: 'Open the chat',
  openNote: 'Open note',
  undo: 'Undo',
  undone: 'undone',
  now: 'Now',
  vaults: 'Vaults',
  newVault: 'New vault',
  currentVault: 'Open now',
  awayVault: 'Not on this phone',
  onPhone: 'On this phone',
  inSync: 'In Numen Sync',
  switchVault: 'switch vault',
} as const

/** The words of the floating bar, for the vault named `vault`. */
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
