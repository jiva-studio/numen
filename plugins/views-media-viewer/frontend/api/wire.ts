/**
 * Wire adapter for media, the creation of text and plugin tasks; the transcript is
 * read and edited, and the properties of a note read, through the plugin SDK.
 */
import {
  resolveAddress,
  type CommandsHost,
  type TaskHost,
  type VaultNotes,
  type VaultTexts,
} from '@numen/plugin-sdk'
import type { Recordings } from '../types'
import { createSources } from './sources'
import { createTextCommand } from './text'
import { createWorkWatcher } from './work'
import { createTranscripts } from './transcripts'

/** The host services the recordings are read and changed through; a window may offer none of them. */
export interface RecordingHosts {
  readonly tasks?: TaskHost | undefined
  readonly texts?: VaultTexts | undefined
  readonly notes?: VaultNotes | undefined
  readonly commands?: CommandsHost | undefined
}

/** The recordings over the host services the plugin was activated with, and the call that tells their tabs the vault changed. */
export function createRecordings(hosts: RecordingHosts): {
  readonly recordings: Recordings
  readonly refresh: (paths: readonly string[]) => void
} {
  const work = createWorkWatcher(
    (onTasks) => hosts.tasks?.watchAll(onTasks) ?? { dispose: () => undefined },
  )
  return {
    recordings: {
      ...createSources(() => hosts.notes, resolveAddress),
      ...createTranscripts(() => hosts.texts),
      ...createTextCommand(() => hosts.commands),
      watchWork: (path, onChange) => work.watch(path, onChange),
      watchChanges: (path, onChange) => work.watchChanges(path, onChange),
    },
    refresh: (paths) => work.refresh(paths),
  }
}
