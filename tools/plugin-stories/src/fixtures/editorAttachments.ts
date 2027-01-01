import type { VaultAttachments } from '@numen/plugin-host'
import lake from './lake.png?url'

/** The example vault holds its picture and new attachments for the life of the story. */
export function createEditorAttachments(): VaultAttachments {
  const files = new Map<string, Uint8Array>()
  const original = 'lake.png'

  return {
    list: (folder) =>
      Promise.resolve(
        folder
          ? []
          : [original, ...files.keys()].map((path) => ({
              path,
              name: path,
              isFolder: false,
              isNote: false,
              type: 'file',
            })),
      ),
    readBytes: async (path) => {
      if (path === original) {
        const response = await fetch(lake)
        if (!response.ok) return { ok: false, error: 'notFound' }
        return { ok: true, value: new Uint8Array(await response.arrayBuffer()) }
      }
      const content = files.get(path)
      return content ? { ok: true, value: content.slice() } : { ok: false, error: 'notFound' }
    },
    createBytes: (path, content) => {
      if (path === original || files.has(path))
        return Promise.resolve({ ok: false, error: 'alreadyExists' })
      files.set(path, content.slice())
      return Promise.resolve({ ok: true, value: path })
    },
  }
}
