import { ref, type Ref } from 'vue'
import { WORDS } from '../words'

/** A theme the phone can draw in. */
interface PhoneTheme {
  readonly id: string
  readonly name: string
}

/** The themes the phone can draw in, and what draws the one chosen; none when the phone has no source of themes. */
export interface ThemeSource {
  readonly list: readonly PhoneTheme[]
  readonly apply: (id: string) => void
}

/** The themes the phone can draw in, the one chosen (empty for the theme of Numen) and the choice of another. */
export interface ThemeChoice {
  readonly list: readonly PhoneTheme[]
  readonly current: Readonly<Ref<string>>
  readonly choose: (id: string) => void
}

/** The choice among the themes of the source; each choice is handed to its apply. */
export function useThemeChoice(source: ThemeSource | undefined): ThemeChoice {
  const current = ref('')
  return {
    list: source?.list ?? [],
    current,
    choose: (id) => {
      current.value = id
      source?.apply(id)
    },
  }
}

/** The name of the theme chosen, Numen for its own. */
export function getThemeName(themes: ThemeChoice): string {
  return themes.list.find((one) => one.id === themes.current.value)?.name ?? WORDS.systemTheme
}
