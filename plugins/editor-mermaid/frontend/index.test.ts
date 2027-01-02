import { createMockPluginContext } from '@numen/plugin-sdk/testing'
import { expect, it, vi } from 'vitest'
import { activate } from './index'

vi.mock('mermaid', () => ({
  default: {
    initialize: vi.fn(),
    render: vi.fn().mockResolvedValue({
      svg: '<svg><foreignObject><div>First<br>Second</div></foreignObject></svg>',
    }),
  },
}))

it('registers a renderer for Mermaid fences alone', () => {
  const plugin = createMockPluginContext()
  activate(plugin)
  const [registration] = plugin.getRegisteredEditorExtensions()
  expect(registration?.renderers).toMatchObject([
    { node: 'FencedCode', language: 'mermaid', display: 'block' },
  ])
})

it('uses the window colors for labels and shapes across diagram types', async () => {
  const { default: mermaid } = await import('mermaid')
  const plugin = createMockPluginContext()
  activate(plugin)
  const renderer = plugin.getRegisteredEditorExtensions()[0]?.renderers?.[0]
  const element = document.createElement('div')
  await renderer?.render(
    {
      source: 'classDiagram',
      text: 'classDiagram',
      language: 'mermaid',
      path: 'Survey.md',
      isReadOnly: true,
    },
    element,
    new AbortController().signal,
  )
  expect(element.querySelector('svg foreignObject br')).toBeTruthy()
  const config = vi.mocked(mermaid.initialize).mock.calls[0]?.[0]
  expect(config?.suppressErrorRendering).toBe(true)
  expect(element.style.getPropertyValue('--mermaid-classText')).toBe('var(--numen-ink)')
  expect(element.style.getPropertyValue('--mermaid-actorBkg')).toBe('var(--numen-raised)')
  expect(element.style.getPropertyValue('--mermaid-signalTextColor')).toBe('var(--numen-ink)')
  expect(element.style.getPropertyValue('--mermaid-taskTextColor')).toBe('var(--numen-ink)')
  expect(element.style.getPropertyValue('--mermaid-pieLegendTextColor')).toBe('var(--numen-ink)')
  expect(element.style.getPropertyValue('--mermaid-flowchartEdgeLabelColor')).toBe(
    'var(--numen-ink)',
  )
})
