/** The rows of every section, the one whose options fill the page in front, and the words of a value in force. */
import { computed, type Ref } from 'vue'
import type { PluginSettingsState } from '@/entities/plugin-settings'
import { formatValue, getSettingRows, readValue } from '../lib/settingRows'
import type { Section } from '../lib/settings'

export function useSettingRows(
  sections: Readonly<Ref<readonly Section[]>>,
  settings: Pick<PluginSettingsState, 'plugins' | 'changed'>,
  page: Readonly<Ref<string>>,
) {
  const rows = computed(() =>
    sections.value
      .flatMap((one) => one.groups ?? [])
      .flatMap((group) => getSettingRows(group.settings, settings.plugins.value)),
  )
  const shown = computed(() => {
    const row = rows.value.find((one) => one.id === page.value)
    return row && { row, value: readValue(row, settings.changed[row.id]) }
  })
  /** Empty while the setting is not read, or holds nothing. */
  function getValueText(setting: string): string {
    const row = rows.value.find((one) => one.id === setting)
    return row ? formatValue(row, readValue(row, settings.changed[setting])) : ''
  }
  return { shown, getValueText }
}
