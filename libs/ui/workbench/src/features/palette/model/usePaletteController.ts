/**
 * What the palette does with its props and keys: the rows in the order they are drawn, the lit row,
 * the panel of actions and the keyboard. The component draws what this returns.
 */
import { computed, type ComputedRef, type Ref, type ShallowRef } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { PaletteAction, PaletteItem } from '../lib/item'
import { getShortcuts, isActionsChord, type PaletteShortcut } from '../lib/keys'
import type { PaletteEvents } from '../ui/Palette.types'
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
