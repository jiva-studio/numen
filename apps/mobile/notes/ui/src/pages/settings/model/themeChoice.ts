import { reportFailure, runInBackground } from '@numen/ui'
import { ref, type Ref } from 'vue'
import type { PhoneTheme, ThemeSource } from '@/entities/theme'
import { t } from '@/shared/lib/t'

/** The themes the phone can draw in, the one chosen (empty for the theme of Numen) and the choice of another. */
export interface ThemeChoice {
  readonly list: readonly PhoneTheme[]
  readonly current: Readonly<Ref<string>>
  readonly choose: (id: string) => void
}

/**
 * The choice among the themes of the source, starting at the one it applies; each choice is handed to its apply, and
 * a choice it fails to apply goes back to the theme still applied.
 */
export function useThemeChoice(source: ThemeSource | undefined): ThemeChoice {
  const current = ref(source?.applied ?? '')
  return {
    list: source?.list ?? [],
    current,
    choose: (id) => {
      current.value = id
      if (source === undefined) return
      runInBackground(
        source.apply(id).then((result) => {
          if (!result.ok && current.value === id) current.value = result.applied
        }),
        reportFailure,
      )
    },
  }
}

/** The name of the theme chosen, Numen for its own. */
export function getThemeName(themes: ThemeChoice): string {
  return themes.list.find((one) => one.id === themes.current.value)?.name ?? t('settings.appearance.systemTheme')
}
