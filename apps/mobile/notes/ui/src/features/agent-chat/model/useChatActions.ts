import { ref, watch } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import type { ChatListRow } from '../lib/chatList'
import { WORDS } from '../words'
import type { useChatArchive } from './useChatArchive'

type Catalogue = ReturnType<typeof useChatArchive>['catalogue']

/**
 * What the menu of one chat works with: whether its new name is being asked, the name, and the rename and the delete of
 * a chat of the history, which report the one that could not be done. Another row starts the menu over.
 */
export function useChatActions(
  getRow: () => ChatListRow | undefined,
  getCatalogue: () => Catalogue,
  onFailure: (failure: ActionFailure) => void,
) {
  const isRenaming = ref(false)
  const title = ref('')
  watch(
    getRow,
    (row) => {
      isRenaming.value = false
      title.value = row?.title ?? ''
    },
    { immediate: true },
  )

  async function report(done: Promise<boolean>, failure: string): Promise<void> {
    if (!(await done)) onFailure({ title: failure, reason: '' })
  }

  return {
    isRenaming,
    title,
    deleteChat: (id: string): void =>
      runInBackground(report(getCatalogue().deleteChat(id), WORDS.deleteFailed), reportFailure),
    rename: (id: string, name: string): void =>
      runInBackground(report(getCatalogue().rename(id, name), WORDS.renameFailed), reportFailure),
  }
}
