import { createMockPluginContext } from '@numen/plugin-sdk/testing'
import { expect, it } from 'vitest'
import { activate } from './index'

it('registers a renderer for Mermaid fences alone', () => {
  const plugin = createMockPluginContext()
  activate(plugin)
  const [registration] = plugin.getRegisteredEditorExtensions()
  expect(registration?.renderers).toMatchObject([
    { node: 'FencedCode', language: 'mermaid', display: 'block' },
  ])
})
