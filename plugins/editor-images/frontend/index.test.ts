import { asValue, type VaultAttachments } from '@numen/plugin-sdk'
import { createMockHostServices, createMockPluginContext } from '@numen/plugin-sdk/testing'
import { expect, it, vi } from 'vitest'
import { activate } from './index'

const files: VaultAttachments = {
  list: async () => [],
  readBytes: async () => asValue(new Uint8Array()),
  createBytes: vi.fn(),
}

it('keeps drawing available when the plugin only has read access', () => {
  const plugin = createMockPluginContext()
  const host = createMockHostServices({ attachments: files })
  activate({ ...plugin, identity: { ...plugin.identity, hasPermission: () => false } }, host)
  const [registration] = plugin.getRegisteredEditorExtensions()
  expect(registration?.extension).toBeUndefined()
  expect(registration?.renderers?.[0]?.node).toBe('Image')
  expect(plugin.getRegisteredCommands()).toEqual([])
})

it('draws an external image without reading a vault file', async () => {
  const plugin = createMockPluginContext()
  const host = createMockHostServices()
  activate(plugin, host)
  const renderer = plugin.getRegisteredEditorExtensions()[0]?.renderers?.[0]
  const element = document.createElement('span')
  const source = '![Lake|320](https://example.org/lake.png)'
  await renderer?.render(
    {
      source,
      path: 'Survey.md',
      isReadOnly: true,
      text: source,
      language: '',
    },
    element,
    new AbortController().signal,
  )
  const image = element.querySelector('img')
  expect(image?.src).toBe('https://example.org/lake.png')
  expect(image?.alt).toBe('Lake')
  expect(image?.width).toBe(320)
})
