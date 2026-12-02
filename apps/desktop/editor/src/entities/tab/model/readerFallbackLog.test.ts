import { describe, expect, it, vi } from 'vitest'
import type { Manifest } from '@numen/core-client'
import { createMockManifest } from '@numen/core-client/testing'
import { createReaderFallbackLog } from './readerFallbackLog'

const MANIFESTS: readonly Manifest[] = [
  createMockManifest('numen.notes', { tabKinds: ['note'] }),
  createMockManifest('numen.editors-text', { tabKinds: ['reader:text'] }),
]

const status = {
  findPluginsOf: (match: (manifest: Manifest) => boolean) =>
    MANIFESTS.filter(match).map((manifest) => manifest.id),
  getPluginFailure: (id: string) =>
    id === 'numen.notes' ? 'The tab kind "note" is registered already' : undefined,
}

describe('the log of a note that opens in the reader of its extension', () => {
  it('records the extension and the reason, and the plugins of a tab kind with no editor', () => {
    const writeLog = vi.fn(async () => undefined)
    const report = createReaderFallbackLog({ logs: { writeLog }, status })

    report('Lectures/Gita.md', { reason: 'no-editor', tabKind: 'note' })
    report('Lectures/Gita.md', { reason: 'no-tab-kind' })
    report('Lectures/Bhagavatam.MD', { reason: 'no-file-kind' })

    expect(writeLog.mock.calls).toStrictEqual([
      [
        {
          level: 'warning',
          source: 'window',
          message: 'Note opened in the reader of its extension',
          properties: {
            extension: 'md',
            reason: 'no-editor',
            tabKind: 'note',
            plugins: [{ id: 'numen.notes', failure: 'The tab kind "note" is registered already' }],
          },
        },
      ],
      [
        {
          level: 'warning',
          source: 'window',
          message: 'Note opened in the reader of its extension',
          properties: { extension: 'md', reason: 'no-tab-kind' },
        },
      ],
      [
        {
          level: 'warning',
          source: 'window',
          message: 'Note opened in the reader of its extension',
          properties: { extension: 'md', reason: 'no-file-kind' },
        },
      ],
    ])
  })
})
