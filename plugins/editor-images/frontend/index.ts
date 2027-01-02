import { definePlugin, isNotePath, type HostServices, type PluginContext } from '@numen/plugin-sdk'
import { findUnusedImages } from './api/unused'
import { t } from './lib/t'
import { createInsertion } from './ui/insertion'
import { createPictures } from './ui/picture'

function registerUnusedCommand(plugin: PluginContext, host: HostServices): void {
  const { attachments, notes } = host.vault
  if (!attachments || !notes) return
  plugin.register.addCommand({
    id: 'image.findUnused',
    handler: async () => {
      try {
        const paths = await findUnusedImages(attachments, notes)
        host.ui.notices.show(paths.length ? paths.join('\n') : t('unused.empty'))
      } catch {
        host.ui.notices.show(t('error.scan'), 'error')
      }
    },
  })
}

function watchChanges(
  host: HostServices,
  refresh: ReturnType<typeof createPictures>['refresh'],
  insertion?: ReturnType<typeof createInsertion>,
) {
  const { attachments, vaults } = host.vault
  let vaultId = vaults?.getState().current?.id
  vaults?.watch(({ current }) => {
    if (current?.id === vaultId) return
    vaultId = current?.id
    refresh()
  })
  host.events.onVaultChange((event) => {
    if (event.renamed?.length) insertion?.followRenames(event.renamed)
    const renamed = event.renamed?.flatMap(({ from, to }) => [from, to]) ?? []
    const paths = [...(event.paths ?? []), ...renamed]
    refresh(
      paths,
      renamed.filter((path) => !isNotePath(path)),
    )
  })
  attachments?.watchDownloads?.((paths) => refresh(paths))
}

export function activate(plugin: PluginContext, host: HostServices): void {
  const { attachments, vaults } = host.vault
  const { renderer, refresh } = createPictures(attachments)
  const canWrite = plugin.identity.hasPermission?.('vault:write') !== false
  const insertion =
    attachments && canWrite
      ? createInsertion({
          files: attachments,
          vaults,
          notices: host.ui.notices,
          isDesktop: plugin.identity.target === 'desktop.notes',
        })
      : undefined
  plugin.register.addEditorExtension?.({
    id: 'images',
    renderers: [renderer],
    ...(insertion && { extension: insertion.extension }),
  })
  watchChanges(host, refresh, insertion)
  if (insertion) {
    plugin.register.addCommand({
      id: 'image.insert',
      handler: (note) => insertion.choose(note.path),
    })
  }
  registerUnusedCommand(plugin, host)
}

export default definePlugin({ activate })
