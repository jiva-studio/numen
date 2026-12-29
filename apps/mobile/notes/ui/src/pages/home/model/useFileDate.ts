import { computed } from 'vue'
import { getDateLocale, getNow } from '@numen/ui'
import { createShortDateFormats, formatShortDate } from '@/shared/lib/shortDate'

/** Formats the date of a file as seen now, in the language of the window. */
export function useFileDate() {
  const formats = computed(() => createShortDateFormats(getDateLocale()))
  return {
    formatDate: (modifiedUnixMs: number): string =>
      formatShortDate(modifiedUnixMs, getNow(), formats.value),
  }
}
