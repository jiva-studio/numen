import { computed, ref } from 'vue'
import { getKeyFromEvent } from '@numen/plugin-host'
import { reportFailure, runInBackground } from '@numen/ui'
import { getConflicts, type ShortcutRow } from '../lib/shortcutChoices'
import { getShortcutText } from '../lib/shortcutDisplay'
import type { ShortcutSettings } from './createShortcutSettings'

export function useShortcutDialog(
  settings: ShortcutSettings,
  getEntry: () => ShortcutRow,
  close: () => void,
) {
  const key = ref('')
  const text = computed(() => getShortcutText(key.value, settings.isMac.value))
  const conflicts = computed(() =>
    getConflicts(settings.rows.value, getEntry(), key.value, settings.isMac.value),
  )
  const conflictNames = computed(() => conflicts.value.map((one) => one.title).join(', '))
  const onCapture = (event: KeyboardEvent) => {
    if (event.key === 'Escape' || event.key === 'Tab') return
    event.preventDefault()
    if (event.isComposing || event.repeat) return
    if (!event.ctrlKey && !event.altKey && !event.metaKey && !/^F\d+$/.test(event.code)) return
    const chord = getKeyFromEvent(event, settings.isMac.value)
    if (chord) key.value = chord
  }
  const onSave = () => {
    if (!key.value) return
    runInBackground(settings.assign(getEntry(), key.value).then(close), reportFailure)
  }
  const onReset = () => {
    runInBackground(settings.reset(getEntry()).then(close), reportFailure)
  }
  return { key, text, conflictNames, onCapture, onSave, onReset }
}
