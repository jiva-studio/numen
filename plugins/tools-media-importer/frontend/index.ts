/**
 * Frontend entrypoint for the Media Importer plugin: web addresses dropped from outside the window
 * become link notes, and the media a link publishes are offered to download.
 */
import { definePlugin, type HostServices, type PluginContext } from '@numen/plugin-sdk'
import { createLinks, links as servedLinks } from './api/wire'
import { t } from './lib/t'
import { getUrls, URI_LIST } from './lib/uriList'
import type { DroppedLinks, Links, Outcome } from './types'

/** Makes link notes of the addresses in a folder, as the plugin's backend does. */
export type CreateLinks = (
  folder: string,
  urls: readonly string[],
) => Promise<Outcome<DroppedLinks>>

/** The items of link.downloadMedia: the video of a link, or its sound alone. */
const MEDIA = ['video', 'audio'] as const

const isMedia = (id: string | undefined): id is (typeof MEDIA)[number] =>
  MEDIA.some((one) => one === id)

export const activate = (
  plugin: PluginContext,
  host: HostServices,
  create: CreateLinks = createLinks,
  links: Links = servedLinks,
): void => {
  plugin.register.dropHandler?.({
    types: [URI_LIST],
    drop: async (folder, data) => {
      const made = await create(folder, getUrls(data[URI_LIST] ?? ''))
      if (!made.ok) {
        host.ui.workspace?.messages.showError(made.error)
        return []
      }
      if (made.value.failed.length > 0) {
        host.ui.workspace?.messages.showError(
          t('error.notCreated', { links: made.value.failed.join(', ') }),
        )
      }
      return made.value.paths
    },
  })
  plugin.register.addCommand({
    id: 'link.downloadMedia',
    listItems: async (target) => {
      if (target.noteType !== undefined && target.noteType !== 'link') return []
      const facts = await links.getLink(target.path)
      return facts.ok && facts.value.isCopyable
        ? MEDIA.map((id) => ({ id, title: t(`media.${id}`) }))
        : []
    },
    handler: async (note, itemId) => {
      if (!isMedia(itemId)) return
      const outcome = await links.copyMedia(note.path, itemId)
      if (!outcome.ok) host.ui.workspace?.messages.showError(outcome.error)
    },
  })
}

export default definePlugin({
  activate,
})
