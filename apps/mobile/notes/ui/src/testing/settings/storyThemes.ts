/**
 * The themes of the themes plugin for the stories of the settings, as the plugin declares them: each swatch is drawn
 * in the tokens of its theme, and a theme chosen is applied to the page.
 */
import { ref } from 'vue'
import type { ThemeMode } from '@/entities/theme'
import type { SettingsApis } from '@/pages/settings'

interface ThemesManifest {
  readonly contributes?: { readonly themes?: readonly { id: string; name: string; file: string }[] }
}

const MANIFEST = Object.values(
  import.meta.glob<ThemesManifest>('../../../../../../../plugins/themes-presets/manifest.json', {
    eager: true,
    import: 'default',
  }),
)[0]

const THEME_FILES = import.meta.glob<string>(
  '../../../../../../../plugins/themes-presets/themes/*.css',
  {
    eager: true,
    query: '?raw',
    import: 'default',
  },
)

const DEFAULT_TOKENS =
  Object.values(
    import.meta.glob<string>(
      '../../../../../../../libs/ui/components/src/shared/tokens/tokens.css',
      {
        eager: true,
        query: '?raw',
        import: 'default',
      },
    ),
  )[0] ?? ''

const THEMES = (MANIFEST.contributes?.themes ?? []).map((one) => ({
  id: one.id,
  name: one.name,
  css: Object.entries(THEME_FILES).find(([path]) => path.endsWith(`/${one.file}`))?.[1] ?? '',
}))

function writeStyle(id: string, css: string): void {
  const style =
    document.getElementById(id) ?? document.head.appendChild(document.createElement('style'))
  style.id = id
  style.textContent = css
}

/** Draws the swatch of every theme, and gives the themes with what applies the one chosen to the page. */
export function createStoryThemes(): SettingsApis['themes'] {
  writeStyle(
    'settings-theme-swatches',
    [
      DEFAULT_TOKENS.replaceAll(':where(:root)', '[data-numen-theme="numen"]'),
      ...THEMES.map((one) => one.css.replaceAll(':root', `[data-numen-theme="${one.id}"]`)),
    ].join('\n'),
  )
  const mode = ref<ThemeMode>('system')
  writeStyle('settings-theme-mode', '')
  writeStyle('settings-theme', '')
  return {
    mode,
    chooseMode: (next) => {
      mode.value = next
      writeStyle(
        'settings-theme-mode',
        `:root { color-scheme: ${next === 'system' ? 'light dark' : next}; }`,
      )
    },
    list: THEMES.map(({ id, name }) => ({ id, name })),
    applied: '',
    apply: (id) => {
      writeStyle('settings-theme', THEMES.find((one) => one.id === id)?.css ?? '')
      return Promise.resolve({ ok: true } as const)
    },
  }
}
