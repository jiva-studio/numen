import { computed, ref, shallowReactive, type Ref } from 'vue'
import type { MessageWriter } from '@numen/plugin-sdk'
import type { Presets, Settings } from '../../lib/presets'
import type { PresetReadResult } from '../../lib/presetResults'
import { WORDS as words } from '../lib/words'

/**
 * The pending write and the unwritten fields of one preset file. The saved settings are those last read
 * or written, and null before the first read. The generation counts the times the person gave the
 * unwritten fields up, so the answer to an earlier write changes nothing.
 */
export interface WriteQueue {
  readonly inflight: {
    isWriting: boolean
    isWriteQueued: boolean
    queuedOptions: WriteOptions | null
    activeWrite: Promise<void> | null
    endWrite: () => void
  }
  readonly unsaved: {
    revision: string
    version: bigint
    saved: Settings | null
    generation: number
    readonly dirtyFields: Set<keyof Settings>
  }
  readonly status: {
    readonly hasExternalChange: Ref<boolean>
    readonly hasFailedWrite: Ref<boolean>
    readonly hasUnsavedSettings: Readonly<Ref<boolean>>
    readonly errorMessage: Ref<string>
  }
}

export function createWriteQueue(): WriteQueue {
  const dirtyFields = shallowReactive(new Set<keyof Settings>())
  const hasExternalChange = ref(false)
  const hasFailedWrite = ref(false)
  return {
    inflight: {
      isWriting: false,
      isWriteQueued: false,
      queuedOptions: null,
      activeWrite: null,
      endWrite: () => undefined,
    },
    unsaved: {
      revision: '',
      version: 0n,
      saved: null,
      generation: 0,
      dirtyFields,
    },
    status: {
      hasExternalChange,
      hasFailedWrite,
      hasUnsavedSettings: computed(
        () => dirtyFields.size > 0 && (hasExternalChange.value || hasFailedWrite.value),
      ),
      errorMessage: ref(''),
    },
  }
}

const takeVersion = (queue: WriteQueue, version: bigint, revision: string): boolean => {
  if (version < queue.unsaved.version) return false
  queue.unsaved.version = version
  queue.unsaved.revision = revision
  return true
}

/** Takes the answer of a read unless an answer of a newer version was taken; a missing file has no version, so its answer is taken always. */
export const takeRead = (
  queue: WriteQueue,
  read: Extract<PresetReadResult, { ok: true }>['value'],
): boolean => {
  if (read.preset) {
    if (!takeVersion(queue, read.version, read.at)) return false
    queue.unsaved.saved = read.preset.settings
    return true
  }
  queue.unsaved.revision = read.at
  queue.unsaved.version = 0n
  return true
}

export interface WriteOptions {
  path: string
  /** The settings of the tab when they are asked for, which a queued write sends. */
  getSettings: () => Settings
  core: Presets
  writeMessage: MessageWriter
}

/** Takes the settings as saved. A field edited during the write stays unwritten. */
const takeWritten = (queue: WriteQueue, sent: Settings, current: Settings): void => {
  queue.unsaved.saved = sent
  for (const field of [...queue.unsaved.dirtyFields]) {
    if (current[field] === sent[field]) queue.unsaved.dirtyFields.delete(field)
  }
}

/** Sends the current settings to the file the read came out of. */
export const sendWrite = async (queue: WriteQueue, options: WriteOptions): Promise<void> => {
  const { path, getSettings, core, writeMessage } = options
  const { generation } = queue.unsaved
  const settings = getSettings()
  writeMessage('')
  let answer
  try {
    answer = await core.write(path, settings, queue.unsaved.revision)
  } catch {
    if (generation !== queue.unsaved.generation) return
    // The window states what failed; the error returned by the call adds nothing the user can act on.
    queue.status.hasFailedWrite.value = true
    queue.status.errorMessage.value = words.unwritten
    return
  }
  if (generation !== queue.unsaved.generation) return
  if (!answer.ok) {
    if (answer.error === 'changed') {
      queue.status.hasExternalChange.value = true
      return
    }
    queue.status.hasFailedWrite.value = true
    queue.status.errorMessage.value = words.notSaved(answer.error)
    writeMessage(queue.status.errorMessage.value, 'error')
    return
  }
  queue.status.hasFailedWrite.value = false
  queue.status.errorMessage.value = ''
  if (!takeVersion(queue, answer.value.version, answer.value.at)) return
  takeWritten(queue, settings, getSettings())
}
