/**
 * The plugin context of a test as the window gives it for the editor settings: the application's
 * two booleans, absent until the test sets them, and handlers told when they arrive or change.
 * Everything else a plugin reads of its context is left out.
 */
import { vi, type Mock } from 'vitest'
import type { Component } from 'vue'
import type { EditorSettings, PluginContext, ViewRegistration } from '@numen/plugin-sdk'

/** The component the plugin registered for the tab kind of a note, as the window mounts it. */
export function getNoteTab(context: PluginContext): Component {
  const registered = (
    context.register.addTabKind as unknown as Mock<(kind: { component: Component }) => void>
  ).mock.calls.at(-1)?.[0]
  if (!registered) throw new Error('the plugin registered no tab kind')
  return registered.component
}

export function createEditorSettingsContext(initial?: EditorSettings) {
  let held = initial
  const views: ViewRegistration[] = []
  const handlers = new Set<(settings: EditorSettings) => void>()
  const context = {
    register: {
      addReader: vi.fn(),
      addTabKind: vi.fn(),
      addCommand: vi.fn(),
      addView: vi.fn((view: ViewRegistration) => views.push(view)),
    },
    settings: {
      get: () => undefined,
      onChange: () => ({ dispose: () => undefined }),
      getEditor: () => held,
      onEditorChange: (handler: (settings: EditorSettings) => void) => {
        handlers.add(handler)
        return { dispose: () => handlers.delete(handler) }
      },
    },
  } as unknown as PluginContext
  return {
    context,
    /** The views the plugin registered. */
    views,
    /** The window loads its settings, or one of them changes. */
    set: (next: EditorSettings) => {
      held = next
      for (const handler of [...handlers]) handler(next)
    },
  }
}
