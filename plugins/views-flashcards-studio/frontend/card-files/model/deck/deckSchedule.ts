/**
 * Which preset schedules a deck, and putting the deck on another.
 */
import { computed, shallowRef, type Ref } from 'vue'
import { getFileName } from '@numen/plugin-sdk'
import type { Presets } from '../../../lib/presets'
import type { PresetReadResult } from '../../../lib/presetResults'
import type { DeckPreset } from '../../../lib/tabs'
import { t } from '../../../lib/t'

const createDefaultPreset = (errorMessage = ''): DeckPreset => ({
  path: '',
  get name() {
    return t('preset.defaults')
  },
  errorMessage,
})

/** The deck's own file, as the scheduler accesses it. */
export interface ScheduledFile {
  readonly version: Ref<string>
  getPath(): string
  flush(): Promise<void>
}

const readDeckPreset = (answer: PresetReadResult): DeckPreset => {
  const readItem = answer.ok ? answer.value.preset : null
  if (readItem === null) return createDefaultPreset()
  const errorMessage = readItem.problems[0] ?? ''
  if (readItem.path === '') return createDefaultPreset(errorMessage)
  return { path: readItem.path, name: readItem.title || getFileName(readItem.path), errorMessage }
}

export function createDeckSchedule(
  presets: Pick<Presets, 'getDeckPreset' | 'scheduleDeck'>,
  file: ScheduledFile,
) {
  const preset = shallowRef(createDefaultPreset())
  const choiceMessage = shallowRef('')

  const refresh = async (): Promise<void> => {
    const answer = await presets.getDeckPreset(file.getPath()).catch(() => null)
    if (answer !== null) preset.value = readDeckPreset(answer)
  }

  const scheduleDeck = async (chosen: string): Promise<void> => {
    await file.flush()
    const answer = await presets
      .scheduleDeck(file.getPath(), chosen, file.version.value)
      .catch(() => null)
    if (answer === null) {
      choiceMessage.value = t('file.unreachable')
      return
    }
    if (answer.ok) {
      file.version.value = answer.value.at
      choiceMessage.value = ''
    } else {
      choiceMessage.value =
        answer.error === 'changed' ? t('deck.notScheduledChanged') : t('deck.notScheduled')
    }
    await refresh()
  }

  const scheduled = computed<DeckPreset>(() =>
    choiceMessage.value === ''
      ? preset.value
      : { ...preset.value, errorMessage: choiceMessage.value },
  )

  return { scheduled, refresh, scheduleDeck }
}
