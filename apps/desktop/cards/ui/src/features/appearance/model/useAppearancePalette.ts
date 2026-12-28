/**
 * The appearance choices as a palette of the window, opened and closed with Ctrl+P (Cmd+P) and read
 * again each time it opens. A choice is written by the window, then shown.
 */
import { computed, onMounted, onUnmounted, ref, type Ref } from 'vue'
import { runInBackground } from '@numen/ui'
import type { Mode, Theme } from '@numen/workbench'
import { formatError } from '@/shared/api/errors'
import type { LanguageSetting } from '@/shared/lib/language'
import { getAppearanceGroups, readAppearancePick } from '../lib/choices'

/**
 * What the appearance palette works with. writeChoice and writeLanguage resolve to why a choice was not
 * written, empty where it was; onOpen reads again what the palette offers each time it opens.
 */
interface AppearancePaletteDeps {
  readonly appearance: {
    readonly state: {
      readonly themes: Ref<readonly Theme[]>
      readonly applied: Ref<string>
      readonly mode: Ref<Mode>
    }
    show(theme: string, mode: Mode): Promise<void>
  }
  readonly language: Readonly<Ref<LanguageSetting>>
  readonly getPluginName: (pluginId: string) => string
  readonly writeChoice: (theme: string, mode: Mode) => Promise<string>
  readonly writeLanguage: (choice: string) => Promise<string>
  readonly onOpen: () => Promise<void>
  readonly write: (text: string, severity: 'error') => void
}

const isToggleChord = (event: KeyboardEvent): boolean =>
  !event.defaultPrevented &&
  (event.ctrlKey || event.metaKey) &&
  !event.altKey &&
  !event.shiftKey &&
  event.key.toLowerCase() === 'p'

export function useAppearancePalette(deps: AppearancePaletteDeps) {
  const { appearance, getPluginName, write } = deps
  const { state } = appearance
  const isOpen = ref(false)
  const query = ref('')
  const groups = computed(() =>
    getAppearanceGroups(
      {
        themes: state.themes.value,
        applied: state.applied.value,
        mode: state.mode.value,
        language: deps.language.value,
        getPluginName,
      },
      query.value,
    ),
  )

  const choose = async (theme: string, mode: Mode): Promise<void> => {
    const reason = await deps.writeChoice(theme, mode)
    if (reason !== '') {
      write(reason, 'error')
      return
    }
    await appearance.show(theme, mode)
  }

  /* -------------------------------- Handlers -------------------------------- */
  function onDismiss() {
    isOpen.value = false
  }

  function onKeyDown(event: KeyboardEvent) {
    if (!isToggleChord(event)) return
    event.preventDefault()
    if (isOpen.value) {
      onDismiss()
      return
    }
    query.value = ''
    isOpen.value = true
    runInBackground(deps.onOpen(), (error) => write(formatError(error), 'error'))
  }

  /** Applies the choice the palette reports; an identity of no kind changes nothing. */
  async function onChoose(id: string) {
    isOpen.value = false
    const pick = readAppearancePick(id)
    if (pick?.kind === 'theme') await choose(pick.theme, state.mode.value)
    if (pick?.kind === 'mode') await choose(state.applied.value, pick.mode)
    if (pick?.kind === 'language') {
      const reason = await deps.writeLanguage(pick.language)
      if (reason !== '') write(reason, 'error')
    }
  }

  /* ---------------------------------- Hooks --------------------------------- */
  onMounted(() => globalThis.addEventListener('keydown', onKeyDown))
  onUnmounted(() => globalThis.removeEventListener('keydown', onKeyDown))

  return { isOpen, query, groups, onChoose, onDismiss }
}
