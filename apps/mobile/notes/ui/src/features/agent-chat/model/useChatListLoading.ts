import type { Ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { useChatArchive } from './useChatArchive'
import { useEdgeLoading } from './useEdgeLoading'

/** Loads the next page of the list of chats when it is scrolled near its end. A search has no further pages. */
export function useChatListLoading(
  scroller: Readonly<Ref<HTMLElement | null>>,
  getArchive: () => ReturnType<typeof useChatArchive> | undefined,
  term: Readonly<Ref<string>>,
): { check: () => void } {
  return useEdgeLoading(scroller, {
    end: {
      getKey: () =>
        term.value ? undefined : getArchive()?.catalogue.page.value?.nextCursor || undefined,
      load: () => {
        const archive = getArchive()
        if (archive) runInBackground(archive.catalogue.loadMore(), reportFailure)
      },
    },
  })
}
