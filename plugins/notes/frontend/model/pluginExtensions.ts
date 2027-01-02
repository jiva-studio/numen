/**
 * The CodeMirror extensions other plugins add to the editor, as the host lists them.
 */
import { computed, shallowRef, type ComputedRef } from 'vue'
import { EditorState, type Extension } from '@codemirror/state'
import type { EditorExtensionEntry, EditorExtensionHost } from '@numen/plugin-sdk'
import type { MarkdownExtension } from '@lezer/markdown'
import { createHandlers, createProseExtension, releaseWidgetFocus, selectSyntax } from '../editor'

/** The extensions of the other plugins, which an editor of a note reads as they change. */
export interface PluginExtensions {
  readonly list: ComputedRef<Extension[]>
  readonly prose: ComputedRef<Extension>
}

/**
 * Follows the entries the host lists, and keeps for each entry whether it can be built; one that cannot
 * is left out and reported to the host after the read that found it.
 */
export function createPluginExtensions(host: EditorExtensionHost | undefined): PluginExtensions {
  const entries = shallowRef<readonly EditorExtensionEntry[]>(host?.get() ?? [])
  host?.onChange((next) => {
    for (const entry of entries.value) {
      if (!next.includes(entry)) releaseWidgetFocus(entry)
    }
    entries.value = next
  })
  const buildable = new WeakMap<object, boolean>()
  const fail = (entry: EditorExtensionEntry, error: unknown) => {
    queueMicrotask(() => host?.fail(entry, error))
  }

  const canBuild = (entry: EditorExtensionEntry): boolean => {
    if (!entry.extension) return true
    const known = buildable.get(entry.extension)
    if (known !== undefined) return known
    try {
      EditorState.create({ extensions: entry.extension })
      buildable.set(entry.extension, true)
      return true
    } catch (error) {
      buildable.set(entry.extension, false)
      fail(entry, error)
      return false
    }
  }

  function reportConflict(entry: EditorExtensionEntry, error: Error) {
    queueMicrotask(() => host?.reportConflict?.(entry, error))
  }

  const selected = computed(() =>
    selectSyntax(entries.value.filter(canBuild), fail, reportConflict),
  )
  const syntax = computed<readonly MarkdownExtension[]>((previous) => {
    const next = selected.value.syntax
    if (previous?.length === next.length && previous.every((rule, i) => rule === next[i]))
      return previous
    return next
  })
  return {
    prose: computed(() => createProseExtension(syntax.value)),
    list: computed(() => {
      const { active } = selected.value
      const extensions = active.flatMap((entry) => (entry.extension ? [entry.extension] : []))
      const handlers = createHandlers(active, fail)
      if (handlers) extensions.push(handlers)
      return extensions
    }),
  }
}
