import { List, MessagesSquare, Waypoints } from '@lucide/vue'
import { t } from '@/shared/lib/t'

/** The two layers of the home screen: the views, and a page opened over them. */
export const LAYERS = [
  {
    id: 'views',
    get label() {
      return t('home.views')
    },
  },
  {
    id: 'page',
    get label() {
      return t('home.page')
    },
  },
]

/** The views of a vault, as the capsule offers them. */
export const VIEWS = [
  {
    id: 'plex',
    get label() {
      return t('home.plex')
    },
    icon: Waypoints,
  },
  {
    id: 'notes',
    get label() {
      return t('home.notes')
    },
    icon: List,
  },
  {
    id: 'chats',
    get label() {
      return t('chat.chats')
    },
    icon: MessagesSquare,
  },
]
