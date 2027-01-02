import { createMockPluginContext } from '@numen/plugin-sdk/testing'
import { expect, it, vi } from 'vitest'
import { activate } from './index'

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
  const render = vi
    .spyOn(mermaid, 'render')
    .mockResolvedValue({ svg: '<svg></svg>', diagramType: 'class' })
  try {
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
    expect(mermaid.mermaidAPI.getConfig().themeVariables).toMatchObject({
      classText: 'var(--numen-ink)',
      actorBkg: 'var(--numen-raised)',
      signalTextColor: 'var(--numen-ink)',
      taskBkgColor: 'var(--numen-raised)',
      taskTextOutsideColor: 'var(--numen-ink)',
      pieLegendTextColor: 'var(--numen-ink)',
      pieTitleTextColor: 'var(--numen-ink)',
    })
  } finally {
    render.mockRestore()
  }
})
