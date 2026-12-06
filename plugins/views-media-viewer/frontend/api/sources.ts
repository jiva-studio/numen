/**
 * Where a tab plays from: a file of the vault from its own address, a note from the address its
 * `media` property names, or, while it names none, the page its `page` property names.
 *
 * A page is framed with scripts and an origin of its own, so only a page a plugin saved in its
 * store is framed: a file of the vault is whatever the vault holds, and the loopback socket serves
 * it with no policy.
 */
import { isNotePath, type AddressSource, type JsonValue, type VaultNotes } from '@numen/plugin-sdk'
import type { RecordingSource } from '../types'

const NOTHING: RecordingSource = { mediaUrl: '', mediaType: '', pageUrl: '' }

/** What an address of a file in a plugin's store begins with. */
const PLUGIN_FILE = 'plugin://'

const readText = (properties: Readonly<Record<string, JsonValue>>, key: string): string => {
  const value = properties[key]
  return typeof value === 'string' ? value : ''
}

export function createSources(
  getNotes: () => Pick<VaultNotes, 'readProperties'> | undefined,
  resolve: (address: string) => Promise<AddressSource>,
) {
  const readNote = async (path: string): Promise<RecordingSource> => {
    const notes = getNotes()
    if (notes === undefined) return NOTHING
    const properties = await notes.readProperties(path)
    const media = readText(properties, 'media')
    if (media !== '') {
      const source = await resolve(media)
      return { mediaUrl: source.url, mediaType: source.mediaType, pageUrl: '' }
    }
    const page = readText(properties, 'page')
    if (!page.startsWith(PLUGIN_FILE)) return NOTHING
    return { ...NOTHING, pageUrl: (await resolve(page)).url }
  }

  return {
    getSource: async (path: string): Promise<RecordingSource> => {
      if (isNotePath(path)) return readNote(path)
      const source = await resolve(path)
      return { mediaUrl: source.url, mediaType: source.mediaType, pageUrl: '' }
    },
  }
}
