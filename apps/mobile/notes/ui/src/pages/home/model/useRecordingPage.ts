import { computed, type Ref } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import { useFileText, type FileTextApi } from '@/features/file-text'
import type { NavigationStack } from '@/shared/model/navigationStack'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import type { HomePage } from '../lib/home'

interface RecordingPages {
  readonly stack: Pick<NavigationStack<HomePage>, 'top'>
  readonly shown: Readonly<Ref<HomePage | null>>
}

interface RecordingSource {
  readonly files: { readonly text: FileTextApi }
  readonly device: { readonly timer: Timer }
  readonly vault: { readonly id: string }
}

/** The recording shown on the page and the text followed while that page is open. */
export function useRecordingPage(
  source: RecordingSource,
  pages: RecordingPages,
  onFailure: (failure: ActionFailure) => void,
) {
  const recording = computed(() =>
    pages.shown.value?.kind === 'recording' ? pages.shown.value : null,
  )
  const { top } = pages.stack
  const path = computed(() => (top.value?.kind === 'recording' ? top.value.path : ''))
  const fileText = useFileText(
    source.files.text,
    source.device.timer,
    { vaultId: computed(() => source.vault.id), path },
    onFailure,
  )
  return { recording, fileText }
}
