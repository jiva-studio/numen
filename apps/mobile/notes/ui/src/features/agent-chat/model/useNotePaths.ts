import { computed, shallowRef, watch, type Ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { VaultFile } from '@/entities/file'
import type { NoteApi } from '@/entities/note'
import { findNoteAddresses } from '../lib/replyLinks'
import type { useChats } from './useChats'

/**
 * The paths of the notes the replies link by a `note://` address, by address. The core is asked when a reply brings
 * an address the replies did not have, and again when the files of the vault change.
 */
export function useNotePaths(
  notes: Pick<NoteApi, 'findNotePaths'>,
  talk: Pick<ReturnType<typeof useChats>, 'chats' | 'answers' | 'card'>,
  files: Readonly<Ref<readonly VaultFile[]>>,
): Readonly<Ref<ReadonlyMap<string, string>>> {
  const paths = shallowRef<ReadonlyMap<string, string>>(new Map())
  const addresses = computed<readonly string[]>((previous) => {
    const texts = [
      ...talk.chats.value.flatMap(({ turns }) => turns.filter(({ isMine }) => !isMine)),
      ...(talk.card.value?.previous.filter(({ isMine }) => !isMine) ?? []),
      talk.answers.live.value?.turn,
      talk.card.value,
    ].map((reply) => reply?.text ?? '')
    const found = [...new Set(texts.flatMap(findNoteAddresses))]
    return previous && isSameList(previous, found) ? previous : found
  })
  let latest: object | undefined

  async function readPaths(): Promise<void> {
    if (addresses.value.length === 0) return
    const request = {}
    latest = request
    const found = await notes.findNotePaths(addresses.value)
    if (latest === request) paths.value = found
  }

  watch([addresses, files], () => runInBackground(readPaths(), reportFailure), { immediate: true })
  return paths
}

const isSameList = (a: readonly string[], b: readonly string[]): boolean =>
  a.length === b.length && a.every((one, at) => one === b[at])
