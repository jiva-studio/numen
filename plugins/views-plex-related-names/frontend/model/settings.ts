/** How many names a note shows and whether an arrow leads each, as the plugin's own settings hold them. */
import { shallowRef, type Ref } from 'vue'
import type { JsonValue, PluginSettings } from '@numen/plugin-sdk'
const SHOW_RELATION_ARROWS = true
const NAMES_PER_NOTE = 6
const NAMES_PER_NOTE_MIN = 1
const NAMES_PER_NOTE_MAX = 12

/** The settings, kept in sync as the person changes them. */
export interface NamesSettings {
  readonly namesPerNote: Readonly<Ref<number>>
  readonly showRelationArrows: Readonly<Ref<boolean>>
}

const parseNamesPerNote = (value: unknown): number =>
  typeof value === 'number' && Number.isFinite(value)
    ? Math.min(Math.max(Math.round(value), NAMES_PER_NOTE_MIN), NAMES_PER_NOTE_MAX)
    : NAMES_PER_NOTE

const parseShowRelationArrows = (value: unknown): boolean =>
  typeof value === 'boolean' ? value : SHOW_RELATION_ARROWS

function follow<T>(
  context: { readonly settings: PluginSettings },
  key: string,
  parse: (value: JsonValue | undefined) => T,
): Ref<T> {
  const value = shallowRef(parse(context.settings.get(key)))
  context.settings.onChange(key, (next) => {
    value.value = parse(next)
  })
  return value
}

/** The settings read from the context, and followed while the plugin is active. */
export function readSettings(context: { readonly settings: PluginSettings }): NamesSettings {
  return {
    namesPerNote: follow(context, 'namesPerNote', parseNamesPerNote),
    showRelationArrows: follow(context, 'showRelationArrows', parseShowRelationArrows),
  }
}
