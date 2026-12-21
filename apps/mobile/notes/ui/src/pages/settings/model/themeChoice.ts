import { ref, type Ref } from 'vue'
import { WORDS } from '../words'

/** A theme the phone can draw in. */
export interface PhoneTheme {
  readonly id: string
  readonly name: string
}

/** The themes the phone can draw in, the one chosen (empty for the theme of Numen) and the choice of another. */
export interface ThemeChoice {
  readonly list: readonly PhoneTheme[]
  readonly current: Readonly<Ref<string>>
  readonly choose: (id: string) => void
}

/** The choice among the themes given; each choice is handed to apply. */
export function createThemeChoice(list: readonly PhoneTheme[], apply: (id: string) => void = () => undefined): ThemeChoice {
  const current = ref('')
  return {
    list,
    current,
    choose: (id) => {
      current.value = id
      apply(id)
    },
  }
}

/** The name of the theme chosen, Numen for its own. */
export function getThemeName(themes: ThemeChoice): string {
  return themes.list.find((one) => one.id === themes.current.value)?.name ?? WORDS.systemTheme
}
