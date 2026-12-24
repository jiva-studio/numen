import type { SettingValue } from '@/entities/plugin-settings'
import { readDictationLanguage } from '@/features/dictation'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { WORDS } from '../words'
import type { SettingsApis } from './settingsApis'

/** The writes of the settings a person changes on a section page; one that failed is reported to `onFailure`. */
export function createSettingWrites(
  { state, language, tabTransition }: Pick<SettingsApis, 'state' | 'language' | 'tabTransition'>,
  onFailure: (failure: ActionFailure) => void,
) {
  const reportFailed = createFailureReporter(onFailure)
  return {
    writeSetting: async (name: string, value: SettingValue): Promise<void> => {
      reportFailed(WORDS.settingNotSaved, await state.settings.write(name, value))
    },
    writeLanguage: async (id: string): Promise<void> => {
      reportFailed(WORDS.languageNotSaved, await language.save(readDictationLanguage(id)))
    },
    writeTransition: async (id: string): Promise<void> => {
      reportFailed(WORDS.transitionNotSaved, await tabTransition.save(id === 'simple'))
    },
  }
}
