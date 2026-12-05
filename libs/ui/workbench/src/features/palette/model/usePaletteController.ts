/**
 * What the palette does with its props and keys: the rows in the order they are drawn, the lit row,
 * the panel of actions and the keyboard. The component draws what this returns.
 */
import { computed, type ComputedRef, type Ref, type ShallowRef } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { PaletteAction, PaletteGroup, PaletteItemId } from '../lib/item'
import type { PaletteMultiProps } from '../lib/multi'
import { getShortcuts, isActionsChord, type PaletteShortcut } from '../lib/keys'
import { useActiveItem } from './activeItem'
import type { PaletteFieldHandle } from './fieldHandle'
import { usePaletteKeys } from './keys'
import { useMultiPick } from './multiPick'
import { usePalettePlaces } from './places'
import { useActionPanelToggle } from './useActionPanelToggle'
import type { PlacedGroup } from '../lib/place'

interface RevealHandle {
  readonly reveal: (item: string) => Promise<void>
}

export interface PaletteController {
  readonly placed: ComputedRef<readonly PlacedGroup[]>
  readonly announcement: ComputedRef<string>
  readonly here: Ref<number>
  readonly actions: ComputedRef<readonly PaletteAction[]>
  readonly hinted: ComputedRef<readonly PaletteShortcut[]>
  readonly isPanelOpen: Ref<boolean>
  readonly handlers: PaletteHandlers
}

interface PaletteHandlers {
  readonly onChooseAction: (action: string) => void
  readonly onChooseAt: (pos: number, second: boolean) => void
  readonly onPress: () => void
  readonly onBackdrop: () => void
  readonly onKeydown: (event: KeyboardEvent) => void
  readonly onOver: (pos: number, event: PointerEvent) => void
}

interface PaletteControllerProps {
  readonly groups: readonly PaletteGroup[]
  readonly multi?: PaletteMultiProps | undefined
  readonly isOpen: boolean
  readonly step: string
  readonly opensOn: string
  readonly from: HTMLElement | null
}

interface PaletteParts {
  readonly field: Readonly<ShallowRef<PaletteFieldHandle | null>>
  readonly results: Readonly<ShallowRef<RevealHandle | null>>
}

export function usePaletteController(
  props: PaletteControllerProps,
  searchQuery: Ref<string>,
  emit: PaletteEvents,
  parts: PaletteParts,
): PaletteController {
  const multiPick = useMultiPick(props, searchQuery, emit)
  const places = usePalettePlaces({ getGroups: () => multiPick.groups.value })
  const active = useActiveItem({
    places: places.places,
    typed: searchQuery,
    onItemActive: (item) => emit('light', item),
    tellChoice: multiPick.tellChoice,
  })
  const { here, activeItem, actions, selectedId, chooseAt } = active
  const hinted = computed(() => getShortcuts(activeItem.value))

  const panel = useActionPanelToggle({
    getActions: () => actions.value,
    getLit: () => activeItem.value?.id,
    choose: (item, action) => emit('choose', item, action),
    dismiss: () => emit('dismiss'),
  })

  const reveal = (): void => {
    const pending = parts.results.value?.reveal(selectedId.value)
    if (pending) runInBackground(pending, reportFailure)
  }

  const { onKey } = usePaletteKeys({
    field: parts.field,
    reveal,
    places,
    active,
    isPanelOpen: panel.open,
    getActions: () => actions.value,
    typed: searchQuery,
    isOpen: () => props.isOpen,
    getStep: () => props.step,
    getOpensOn: () => props.opensOn,
    getOpenedFrom: () => props.from,
    goBack: () => emit('back'),
    submit: () => emit('submit', searchQuery.value),
    dismiss: () => emit('dismiss'),
  })

  const onKeydown = (event: KeyboardEvent): void => {
    if (props.multi && isActionsChord(event)) {
      event.preventDefault()
      chooseAt(here.value, false)
    } else onKey(event)
  }

  const onOver = (pos: number, event: PointerEvent): void => {
    if (!panel.open.value) active.highlightAt(pos, event)
  }

  return {
    placed: places.placed,
    announcement: places.announcement,
    here,
    actions,
    hinted,
    isPanelOpen: panel.open,
    handlers: {
      onChooseAction: panel.chooseAction,
      onChooseAt: chooseAt,
      onPress: panel.onPress,
      onBackdrop: panel.onBackdrop,
      onKeydown,
      onOver,
    },
  }
}

export interface PaletteEvents {
  /**
   * An item was chosen with the requested action. Both identifiers belong to
   * the caller and are returned unchanged.
   */
  (event: 'choose', item: string, action: string): void
  /**
   * The item highlighted by the keyboard, emitted whenever it changes. When the
   * list changes under the keyboard, it is emitted once after the list settles.
   */
  (event: 'light', item: PaletteItemId): void
  /**
   * Backspace was pressed in an empty field. The caller keeps the steps and
   * decides what going back means.
   */
  (event: 'back'): void
  /** In the multiple step, a row was asked to be checked or unchecked. */
  (event: 'toggle', id: string): void
  /** In the multiple step, the row that creates an item was chosen, with the text as typed. */
  (event: 'create', text: string): void
  /** Enter was pressed with no row to choose; the text is as typed. */
  (event: 'submit', text: string): void
  /** Requests that the palette close. */
  (event: 'dismiss'): void
}
