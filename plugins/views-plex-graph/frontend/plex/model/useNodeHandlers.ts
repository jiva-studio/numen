/** The listeners of each drawn note, created once per note, so a note keeps the same functions while it is drawn and is not redrawn for them. */
import type { MenuTrigger } from '@numen/ui'
import { watch } from 'vue'
import type { Position } from '../../lib/layout/node'
import type { PlexDestination } from '../../lib/plexGraph'

/** What a note reports, each with the id of the note. */
export interface NodeReports {
  readonly activate: (id: string) => void
  readonly show: (id: string, showing: PlexDestination) => void
  readonly reach: (id: string, pointer: PointerEvent) => void
  readonly ask: (id: string) => void
  readonly openMenu: (id: string, at: Position, trigger: MenuTrigger) => void
  readonly setAttention: (id: string, isAttended: boolean) => void
}

export interface NodeListeners {
  readonly activate: () => void
  readonly show: (showing: PlexDestination) => void
  readonly reach: (pointer: PointerEvent) => void
  readonly ask: () => void
  readonly openMenu: (at: Position, trigger: MenuTrigger) => void
  readonly setAttention: (isAttended: boolean) => void
}

/** `ids` are the notes that are drawn: the listeners of any other note are dropped. */
export function useNodeHandlers(
  reports: NodeReports,
  ids?: () => readonly string[],
): (id: string) => NodeListeners {
  const listenersById = new Map<string, NodeListeners>()

  if (ids) {
    watch(ids, (current) => {
      const alive = new Set(current)
      for (const id of listenersById.keys()) if (!alive.has(id)) listenersById.delete(id)
    })
  }

  return (id) => {
    let listeners = listenersById.get(id)
    if (!listeners) {
      listeners = {
        activate: () => reports.activate(id),
        show: (showing) => reports.show(id, showing),
        reach: (pointer) => reports.reach(id, pointer),
        ask: () => reports.ask(id),
        openMenu: (at, trigger) => reports.openMenu(id, at, trigger),
        setAttention: (isAttended) => reports.setAttention(id, isAttended),
      }
      listenersById.set(id, listeners)
    }
    return listeners
  }
}
