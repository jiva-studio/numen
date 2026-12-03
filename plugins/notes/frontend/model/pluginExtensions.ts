/**
 * The CodeMirror extensions other plugins add to the editor, as the host lists them.
 */
import { computed, shallowRef, type ComputedRef } from 'vue'
import { EditorState, type Extension } from '@codemirror/state'
import type { EditorExtensionEntry, EditorExtensionHost } from '@numen/plugin-sdk'

/** The extensions of the other plugins, which an editor of a note reads as they change. */
export interface PluginExtensions {
  readonly list: ComputedRef<Extension[]>
}

/**
 * Follows the entries the host lists, and keeps for each entry whether it can be built; one that cannot
 * is left out and reported to the host after the read that found it.
 */
export function createPluginExtensions(host: EditorExtensionHost | undefined): PluginExtensions {
  const entries = shallowRef<readonly EditorExtensionEntry[]>(host?.get() ?? [])
  host?.onChange((next) => {
    entries.value = next
  })
  const buildable = new WeakMap<object, boolean>()

  const canBuild = (entry: EditorExtensionEntry): boolean => {
    const known = buildable.get(entry.extension)
    if (known !== undefined) return known
    try {
      EditorState.create({ extensions: entry.extension })
      buildable.set(entry.extension, true)
      return true
    } catch (error) {
      buildable.set(entry.extension, false)
      queueMicrotask(() => host?.fail(entry, error))
      return false
    }
  }

  return {
    list: computed(() => entries.value.filter(canBuild).map((entry) => entry.extension)),
  }
}
