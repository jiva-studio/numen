import type { Result } from '@numen/result'
import type { SettingValue } from '@/entities/plugin-settings'
import { readDictationLanguage } from '@/features/dictation'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import type { SettingsApis } from './settingsApis'

/** The writes of the settings a person changes on a section page; one that failed is reported to `onFailure`. */
export function createSettingWrites(
  {
    state,
    language,
    tabTransition,
    appLanguage,
  }: Pick<SettingsApis, 'state' | 'language' | 'tabTransition' | 'appLanguage'>,
  onFailure: (failure: ActionFailure) => void,
) {
  const reportFailed = createFailureReporter(onFailure)
  const reportResult = (title: string, saved: Result<undefined, string>): void => {
    if (!saved.ok) reportFailed(title, saved.error)
  }
  return {
    writeSetting: async (name: string, value: SettingValue): Promise<void> => {
      reportResult(t('settings.notSaved'), await state.settings.write(name, value))
    },
    writeLanguage: async (id: string): Promise<void> => {
      reportResult(t('settings.dictation.languageNotSaved'), await language.save(readDictationLanguage(id)))
    },
    writeTransition: async (id: string): Promise<void> => {
      reportResult(t('settings.appearance.transitionNotSaved'), await tabTransition.save(id === 'simple'))
    },
    writeAppLanguage: async (id: string): Promise<void> => {
      reportResult(t('settings.appearance.languageNotSaved'), await appLanguage.save(id))
    },
  }
}
