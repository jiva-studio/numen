import type { Result } from '@numen/result'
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
  const reportResult = (title: string, saved: Result<undefined, string>): void => {
    if (!saved.ok) reportFailed(title, saved.error)
  }
  return {
    writeSetting: async (name: string, value: SettingValue): Promise<void> => {
      reportResult(WORDS.settingNotSaved, await state.settings.write(name, value))
    },
    writeLanguage: async (id: string): Promise<void> => {
      reportResult(WORDS.languageNotSaved, await language.save(readDictationLanguage(id)))
    },
    writeTransition: async (id: string): Promise<void> => {
      reportResult(WORDS.transitionNotSaved, await tabTransition.save(id === 'simple'))
    },
  }
}
