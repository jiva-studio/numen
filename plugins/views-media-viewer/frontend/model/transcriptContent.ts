import { computed, ref, shallowRef } from 'vue'
import { formatErrorMessage } from '@numen/plugin-sdk'
import { getText } from '../lib/cues'
import type { Cue, Recordings } from '../types'

type Source = Awaited<ReturnType<Recordings['getSource']>>

export interface TranscriptContentOptions {
  readonly recordings: Recordings
  readonly path: string
  readonly isOpen: () => boolean
  /** Whether the text shows times; a recording whose text has none may be given a text. */
  readonly hasTimes: () => boolean
  /** Hands the source and the text that were read to whoever plays and edits them. */
  readonly onRead: (source: Source, text: string) => void
  /** Drops what the person wrote and has not saved, before the text is read again. */
  readonly onReplace: () => void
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
  const { recordings, path, isOpen, hasTimes, onRead, onReplace } = options
  const cues = shallowRef<readonly Cue[]>([])
  /** Whether the live text has no times, such as an article: it is shown as it is and not edited. */
  const isArticle = ref(false)
  const pageUrl = ref('')
  const canCreateText = ref(false)
  const isWorking = ref(false)
  const isLoading = ref(true)
  const error = ref('')
  const isEditable = computed(() => !isWorking.value && !isArticle.value)
  const isStartable = computed(
    () =>
      !isLoading.value &&
      !isWorking.value &&
      !hasTimes() &&
      !isArticle.value &&
      canCreateText.value,
  )
  const guard = createRequestGuard()

  async function read(): Promise<void> {
    const mine = guard.begin()
    try {
      const [source, transcriptCues, article, isCreatable] = await Promise.all([
        recordings.getSource(path),
        recordings.readTranscript(path),
        recordings.readArticle(path),
        recordings.canCreateText(path),
      ])
      if (!mine.isLatest()) return
      pageUrl.value = source.pageUrl
      cues.value = transcriptCues
      isArticle.value = transcriptCues.length === 0 && article !== ''
      canCreateText.value = isCreatable
      onRead(source, isArticle.value ? article : getText(transcriptCues))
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

  async function createText(): Promise<void> {
    if (!isOpen()) return
    try {
      await recordings.createText(path)
      onReplace()
      await read()
    } catch (err) {
      reportFailure(err)
    }
  }

  return {
    state: { cues, isArticle, pageUrl, canCreateText, isWorking, isLoading, error, isEditable, isStartable },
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
