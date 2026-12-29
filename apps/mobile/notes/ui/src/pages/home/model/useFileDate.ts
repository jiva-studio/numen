import { computed } from 'vue'
import { getDateLocale, getNow } from '@numen/ui'
import { createFileDateFormats, formatFileDate } from '../lib/fileDate'

/** Formats the date of a file as seen now, in the language of the window. */
export function useFileDate() {
  const formats = computed(() => createFileDateFormats(getDateLocale()))
  return {
    formatDate: (modifiedUnixMs: number): string =>
      formatFileDate(modifiedUnixMs, getNow(), formats.value),
  }
}
