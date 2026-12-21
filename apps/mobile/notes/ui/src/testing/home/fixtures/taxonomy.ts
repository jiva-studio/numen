/**
 * The backend of the Taxonomy plugin for the phone screen: the tags of the frontmatter of each note of the vault in
 * view, answered on the wire the phone names for its plugins. The real backend is the Go plugin the core links in;
 * the stories run without a core, so this one call is stood in for at the edge, in the shape the plugin's API gives.
 */
import type { Wire } from '@numen/plugin-sdk/wire'
import type { Entry } from './vaults'

/** The address of the core of the stories; nothing listens there, the wire's fetch answers. */
const STORY_CORE = 'http://127.0.0.1:41000'

const TAG_MAP_PATH = '/md.numen.tools.taxonomy/GetTagMap'

const readTagMap = (entries: readonly Entry[]) => ({
  tags: Object.fromEntries(
    entries.flatMap((entry) => (entry.tags?.length ? [[entry.path, entry.tags]] : [])),
  ),
})

/** The wire of the phone of the stories: GetTagMap answers the tags of the notes `getEntries` gives. */
export function createStoryWire(getEntries: () => readonly Entry[]): Wire {
  const answer = (input: RequestInfo | URL): Promise<Response> => {
    const url = new URL(String(input instanceof Request ? input.url : input))
    if (url.pathname !== TAG_MAP_PATH) {
      return Promise.resolve(
        Response.json({ code: 'not_found', message: url.pathname }, { status: 404 }),
      )
    }
    return Promise.resolve(Response.json(readTagMap(getEntries())))
  }
  return { origin: STORY_CORE, token: 'story', fetch: answer }
}
