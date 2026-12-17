/** The views and the avatar the stories and tests put on a floating bar. */
import { List, MessagesSquare, Waypoints } from '@lucide/vue'
import type { BarAvatar, BarView } from '../types'

export const VIEWS: readonly BarView[] = [
  { id: 'map', label: 'Map', icon: Waypoints },
  { id: 'list', label: 'List', icon: List },
  { id: 'chats', label: 'Chats', icon: MessagesSquare },
]

export const AVATAR: BarAvatar = { initial: 'G', hue: 4, label: 'Garden, switch' }
