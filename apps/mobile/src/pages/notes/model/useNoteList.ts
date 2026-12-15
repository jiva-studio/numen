import { onBeforeUnmount, ref, shallowRef } from 'vue'
import type { NoteRow } from '@/entities/note'
import { useVaultChanges, type WatchVaultChanges } from '@/entities/vault'
import { formatError } from '@/shared/api/errors'

/** The notes of the vault, listed on mount and again on every change of the vault. */
export function useNoteList(listNotes: () => Promise<readonly NoteRow[]>, watch: WatchVaultChanges) {
  const rows = shallowRef<readonly NoteRow[]>([])
  const errorMessage = ref('')
  const isLoading = ref(true)
  let latestList = 0

  const list = async (): Promise<void> => {
    latestList += 1
    const mine = latestList
    try {
      const listed = await listNotes()
      if (mine !== latestList) return
      rows.value = listed
      errorMessage.value = ''
    } catch (why) {
      if (mine === latestList) errorMessage.value = formatError(why)
    } finally {
      if (mine === latestList) isLoading.value = false
    }
  }

  void list()
  useVaultChanges(watch, () => void list())
  onBeforeUnmount(() => {
    latestList += 1
  })

  return { rows, errorMessage, isLoading }
}
