import { effectScope, nextTick, ref, shallowRef } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import type { NoteGraph } from '@numen/plugin-sdk'
import { createShownPaths } from './shownPaths'
import { useNames } from './useNames'

describe('useNames', () => {
  it('tracks shown paths across path changes and disposes cleanly', async () => {
    const shown = createShownPaths()
    const releases: string[] = []
    const reader = {
      acquire: vi.fn((path: string) => ({
        noteGraph: shallowRef<NoteGraph | null>(null),
        isLoaded: shallowRef(true),
        release: () => {
          releases.push(path)
        },
      })),
    }
    const commands = { run: vi.fn(async () => '') }
    const reportFailure = vi.fn()
    const settings = {
      namesPerNote: shallowRef(6),
      showRelationArrows: shallowRef(true),
    }

    const currentPath = ref('notes/A.md')
    const scope = effectScope()
    const model = scope.run(() =>
      useNames(
        { reader, commands, settings, shown, reportFailure },
        'above',
        () => currentPath.value,
      ),
    )!

    expect(shown.has('notes/A.md')).toBe(true)

    currentPath.value = 'notes/B.md'
    await nextTick()

    expect(shown.has('notes/A.md')).toBe(false)
    expect(shown.has('notes/B.md')).toBe(true)
    expect(releases).toEqual(['notes/A.md'])

    model.choose('notes/Target.md')
    expect(commands.run).toHaveBeenCalledWith(
      'app:file.reveal',
      { path: 'notes/Target.md', title: '', isFolder: false, others: [], tab: '' },
      undefined,
      { kind: 'plex' },
    )

    scope.stop()
    expect(shown.has('notes/B.md')).toBe(false)
    expect(releases).toEqual(['notes/A.md', 'notes/B.md'])
  })
})
