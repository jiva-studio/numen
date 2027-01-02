import { definePlugin, type EditorRenderer, type PluginContext } from '@numen/plugin-sdk'
import manifest from '../manifest.json'
import { readPage, type WebEmbed } from './lib/address'
import { readVideoSource, webSyntax } from './lib/syntax'
import { renderEmbed } from './ui/embed'

function createRenderer(
  plugin: PluginContext,
  node: string,
  read: (source: string) => WebEmbed | undefined,
): EditorRenderer {
  return {
    node,
    display: 'block',
    canRender: (input) => read(input.source) !== undefined,
    render: (input, element) => {
      const embed = read(input.source)
      if (!embed) return
      renderEmbed(element, embed, manifest.contributes.frameOrigins, async (url) => {
        const result = await plugin.identity.openExternal(url)
        return result.ok
      })
    },
  }
}

export function activate(plugin: PluginContext): void {
  plugin.register.addEditorExtension?.({
    id: 'webEmbeds',
    syntax: webSyntax,
    renderers: [
      createRenderer(plugin, 'WebVideo', readVideoSource),
      createRenderer(plugin, 'HTMLBlock', readPage),
    ],
  })
}

export default definePlugin({ activate })
