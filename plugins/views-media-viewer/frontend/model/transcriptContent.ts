import { computed, ref, shallowRef } from 'vue'
import { formatErrorMessage, type CommandItem } from '@numen/plugin-sdk'
import { getText } from '../lib/cues'
import type { Cue, Recordings } from '../types'

type Source = Awaited<ReturnType<Recordings['getSource']>>

export interface TranscriptContentOptions {
  readonly recordings: Recordings
  readonly path: string
  readonly isOpen: () => boolean
  readonly onRead: (source: Source, text: string) => void
  readonly onReplace: () => void
}

async function fetchRecording(recordings: Recordings, path: string) {
  const [source, cues, article, textItems] = await Promise.all([
    recordings.getSource(path),
    recordings.readTranscript(path),
    recordings.readArticle(path),
    recordings.listTextItems(path),
  ])
  return { source, cues, article, textItems }
}

function createRequestGuard() {
  let latest = 0
  let isClosed = false
  return {
    begin: () => {
      const mine = ++latest
      return { isLatest: () => !isClosed && mine === latest }
    },
    close: () => {
      isClosed = true
    },
  }
}

/** What the recording holds on the disk: the cues or the article, whether work runs on it, and what the last read failed on. */
export function createTranscriptContent(options: TranscriptContentOptions) {
  const { recordings, path, isOpen, onRead, onReplace } = options
  const cues = shallowRef<readonly Cue[]>([])
  /** Whether the live text has no times, such as an article: it is shown as it is and not edited. */
  const isArticle = ref(false)
  const pageUrl = ref('')
  /** The choices offered by the handlers that create the text of the recording. */
  const textItems = shallowRef<readonly CommandItem[]>([])
  const canCreateText = computed(() => textItems.value.length > 0)
  const isWorking = ref(false)
  const isLoading = ref(true)
  const error = ref('')
  const isEditable = computed(() => !isWorking.value && !isArticle.value)
  const guard = createRequestGuard()

  async function read(): Promise<void> {
    const mine = guard.begin()
    try {
      const found = await fetchRecording(recordings, path)
      if (!mine.isLatest()) return
      pageUrl.value = found.source.pageUrl
      cues.value = found.cues
      isArticle.value = found.cues.length === 0 && found.article !== ''
      textItems.value = found.textItems
      onRead(found.source, isArticle.value ? found.article : getText(found.cues))
      error.value = ''
    } catch (err) {
      if (!mine.isLatest()) return
      error.value = formatErrorMessage(err)
    } finally {
      if (mine.isLatest()) isLoading.value = false
    }
  }

  /** Shows the failure of an operation that ran in the background. */
  const reportFailure = (err: unknown): void => {
    if (isOpen()) error.value = formatErrorMessage(err)
  }

  /** Work on the recording began or ended: the words are read again. */
  function setWorking(next: boolean): void {
    if (!isOpen() || (!next && !isWorking.value)) return
    isWorking.value = next
    read().catch(reportFailure)
  }

  /** Reads the recording and again each time the work on it or its files change; returns how to stop. */
  function watch(): { readonly firstRead: Promise<void>; readonly stop: () => void } {
    const firstRead = read()
    const stopWorking = recordings.watchWork(path, setWorking)
    const stopChanges = recordings.watchChanges(path, () => {
      if (isOpen()) read().catch(reportFailure)
    })
    return {
      firstRead,
      stop: () => {
        stopWorking()
        stopChanges()
        guard.close()
        cues.value = []
      },
    }
  }

  async function createText(itemId?: string): Promise<void> {
    if (!isOpen()) return
    try {
      await recordings.createText(path, itemId)
      onReplace()
      await read()
    } catch (err) {
      reportFailure(err)
    }
  }

  return {
    canCreateText,
    state: { textItems, cues, isArticle, pageUrl, isWorking, isLoading, error, isEditable },
    reportFailure,
    setWorking,
    watch,
    createText,
    reload: (): void => {
      onReplace()
      read().catch(reportFailure)
    },
  }
}
