/** The cards of the first page of the settings under the one of the identity, and the icon of each section in them. */
import { markRaw, type Component } from 'vue'
import { Bot, Cloud, CreditCard, FolderClosed, MessageSquare, Mic, Palette, Search, Waypoints } from '@lucide/vue'
import type { TextKey } from '@/shared/lib/t'

/** A card of the first page: its sections by id, each with its icon, under a title when it has one, and first the switch of the AI services with `hasAiSwitch`. */
export interface RootGroup {
  readonly hasAiSwitch?: boolean
  readonly title?: TextKey
  readonly icons: Readonly<Record<string, Component>>
}

export const ROOT_GROUPS: readonly RootGroup[] = [
  { icons: { subscription: markRaw(CreditCard), vaults: markRaw(FolderClosed) } },
  {
    title: 'settings.root.app',
    icons: { appearance: markRaw(Palette), dictation: markRaw(Mic), sync: markRaw(Cloud) },
  },
  { title: 'settings.root.notes', icons: { plex: markRaw(Waypoints), search: markRaw(Search) } },
  {
    title: 'settings.root.ai',
    hasAiSwitch: true,
    icons: { agent: markRaw(Bot), 'chat-history': markRaw(MessageSquare) },
  },
]
