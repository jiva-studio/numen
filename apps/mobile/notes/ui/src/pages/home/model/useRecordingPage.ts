import { computed, type Ref } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import { useFileText, type FileTextApi } from '@/features/file-text'
import type { HomePage } from '../lib/home'

interface RecordingPages {
  readonly page: Readonly<Ref<HomePage | null>>
  readonly shown: Readonly<Ref<HomePage | null>>
}

/** The recording shown on the page and the text followed while that page is open. */
export function useRecordingPage(api: FileTextApi, timer: Timer, pages: RecordingPages) {
  const recording = computed(() =>
    pages.shown.value?.kind === 'recording' ? pages.shown.value : null,
  )
  const path = computed(() => (pages.page.value?.kind === 'recording' ? pages.page.value.path : ''))
  const fileText = useFileText(api, timer, path)
  return { recording, fileText }
}
