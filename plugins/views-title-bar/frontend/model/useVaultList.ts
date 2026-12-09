/** The list of vaults the title opens: its rows, its position and the effect of choosing a row. */
import { computed, ref, type ComputedRef, type Ref } from 'vue'
import { measureLength, measureRect, splitLeadingEmoji, type ListItem } from '@numen/ui'
import type { VaultsState } from '@numen/plugin-sdk'
import { TITLE_BAR_WORDS } from '../lib/words'

/** The id of the last row of the list; its NUL character keeps it apart from every vault id. */
const CREATE_VAULT_ROW = '\u0000create-vault'

/** The token of the room between the bottom of the title bar and what hangs under it. */
const TITLE_BAR_GAP = '--numen-title-bar-gap'

export interface VaultListSources {
  readonly trigger: Readonly<Ref<HTMLElement | null>>
  readonly getVaults: () => VaultsState
  readonly canCreate: () => boolean
  readonly onCreate: () => void
  readonly onSwitch: (id: string) => void
}

/** What the popup that draws the list is given. */
interface VaultListPopup {
  readonly items: readonly ListItem[]
  readonly modelValue: string | null
  readonly at: { readonly x: number; readonly y: number }
  readonly asking: number
}

export interface VaultList {
  readonly hasVaults: ComputedRef<boolean>
  readonly isListOpen: ComputedRef<boolean>
  readonly popup: ComputedRef<VaultListPopup>
  /** The emoji each vault whose name starts with one is drawn with, by vault id. */
  readonly emojis: ComputedRef<ReadonlyMap<string, string>>
  readonly toggle: () => void
  readonly select: (id: string) => void
  readonly close: () => void
}

export function useVaultList(sources: VaultListSources): VaultList {
  const { trigger, getVaults, canCreate, onCreate, onSwitch } = sources
  const isOpen = ref(false)
  const anchor = ref({ x: 0, y: 0 })
  const triggerWidth = ref(0)
  const hasVaults = computed(() => getVaults().current !== null && getVaults().vaults.length > 0)
  const isListOpen = computed(() => isOpen.value && hasVaults.value)
  const emojis = computed<ReadonlyMap<string, string>>(
    () =>
      new Map(
        [...getVaults().vaults, ...(getVaults().cloud ?? [])].flatMap(({ id, name }) => {
          const { emoji } = splitLeadingEmoji(name)
          return emoji === '' ? [] : [[id, emoji] as const]
        }),
      ),
  )
  const popup = computed<VaultListPopup>(() => ({
    items: [
      ...getVaults().vaults.map(({ id, name }) => ({ id, text: splitLeadingEmoji(name).label })),
      ...(getVaults().cloud ?? []).map(({ id, name }) => ({
        id,
        text: splitLeadingEmoji(name).label,
        group: TITLE_BAR_WORDS.cloud,
      })),
      ...(canCreate()
        ? [{ id: CREATE_VAULT_ROW, text: TITLE_BAR_WORDS.createVault, hasSeparator: true }]
        : []),
    ],
    modelValue: getVaults().current?.id ?? null,
    at: anchor.value,
    asking: triggerWidth.value,
  }))

  function toggle(): void {
    if (isOpen.value) {
      isOpen.value = false
      return
    }
    const box = measureRect(trigger.value)
    const gap = trigger.value ? measureLength(trigger.value, TITLE_BAR_GAP) : 0
    anchor.value = { x: box?.left ?? 0, y: (box?.bottom ?? 0) + gap }
    triggerWidth.value = box?.width ?? 0
    isOpen.value = true
  }

  function select(id: string): void {
    isOpen.value = false
    if (id === CREATE_VAULT_ROW) onCreate()
    else if (id !== (getVaults().current?.id ?? null)) onSwitch(id)
  }

  function close(): void {
    isOpen.value = false
  }

  return { hasVaults, isListOpen, popup, emojis, toggle, select, close }
}
