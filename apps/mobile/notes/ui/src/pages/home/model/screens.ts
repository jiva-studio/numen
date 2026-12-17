import { List, MessagesSquare, Waypoints } from '@lucide/vue'
import { WORDS } from '../words'

/** The two layers of the home screen: the views, and a page opened over them. */
export const LAYERS = [
  { id: 'views', label: WORDS.views },
  { id: 'page', label: WORDS.page },
]

/** The views of a vault, as the capsule offers them. */
export const VIEWS = [
  { id: 'plex', label: WORDS.plex, icon: Waypoints },
  { id: 'notes', label: WORDS.notes, icon: List },
  { id: 'chats', label: WORDS.chats, icon: MessagesSquare },
]
