/**
 * The rows a section draws from the settings it lists. One rule decides how a setting is changed: the editor
 * `sections.json` names, else the one its declared type implies (boolean: a switch; enum and range: options). A
 * setting of another type that names no editor is not drawn. A switch changes in its row; options open a sheet. The
 * options are the ones `sections.json` lists, else the ones the manifest declares; a setting edited by options that
 * has none is an error in `sections.json`. Every row has a second line: the one `sections.json` gives, else the
 * description in the manifest; a listed setting with neither is an error in `sections.json` too.
 */
import { getSettingKey, getSettingOptionKey } from '@numen/core-client'
import { getManifestText } from '@numen/plugin-host'
import type { DeclaredSetting, DeclaringPlugin, SettingValue } from '@/entities/plugin-settings'
import type { ListedOption, ListedSetting, SettingEditor } from './settings'

/** One option of a setting, as its sheet lists it. */
interface RowOption {
  readonly id: string
  readonly text: string
  readonly detail?: string
}

/** One drawn setting: its name, its quieter line, how it is changed, and its declaration. */
export interface SettingRow {
  readonly id: string
  readonly title: string
  readonly detail: string
  readonly editor: SettingEditor
  readonly listed: ListedSetting
  readonly declared: DeclaredSetting
  readonly options: readonly RowOption[]
}

const TYPE_EDITORS: Readonly<Partial<Record<string, SettingEditor>>> = {
  boolean: 'switch',
  enum: 'options',
  range: 'options',
}

/** The rows of the listed settings; one its plugin does not declare, or with no editor, is left out. */
export function getSettingRows(
  listed: readonly ListedSetting[],
  plugins: readonly DeclaringPlugin[],
): readonly SettingRow[] {
  return listed.flatMap((one) => {
    const declared = findSetting(one.setting, plugins)
    if (!declared) return []
    const editor = one.editor ?? TYPE_EDITORS[declared.type]
    return editor ? [getRow(one, declared, editor)] : []
  })
}

function getRow(one: ListedSetting, declared: DeclaredSetting, editor: SettingEditor): SettingRow {
  const detail = one.detail ?? declared.description ?? ''
  if (!detail) throw new Error(`sections.json lists ${one.setting} with no second line`)
  const options = getOptions(one, declared)
  if (editor === 'options' && options.length === 0) {
    throw new Error(`sections.json lists ${one.setting} with no options`)
  }
  return {
    id: one.setting,
    title: one.title ?? declared.title,
    detail,
    editor,
    listed: one,
    declared: { ...declared, default: one.default ?? declared.default },
    options,
  }
}

function findSetting(
  name: string,
  plugins: readonly DeclaringPlugin[],
): DeclaredSetting | undefined {
  const cut = name.lastIndexOf('/')
  const plugin = plugins.find((one) => one.id === name.slice(0, cut))
  const setting = plugin?.settings.find((one) => one.key === name.slice(cut + 1))
  return plugin && setting && translateSetting(plugin.id, setting)
}

function translateSetting(pluginId: string, setting: DeclaredSetting): DeclaredSetting {
  const { key, title, description = '', options } = setting
  return {
    ...setting,
    title: getManifestText(pluginId, getSettingKey(key, 'title'), title),
    description: getManifestText(pluginId, getSettingKey(key, 'description'), description),
    options: options?.map((one) => ({
      ...one,
      title: getManifestText(pluginId, getSettingOptionKey(key, one.value, 'title'), one.title ?? one.value),
    })) ?? null,
  }
}

/** The value the setting holds: the one changed, else the one stored, else the default. */
export function readValue(row: SettingRow, changed: SettingValue | undefined): SettingValue {
  return changed ?? row.declared.value ?? row.declared.default ?? null
}

/** The value an option of the row stands for, in the type the setting declares. */
export function readOption(row: SettingRow, id: string): SettingValue {
  if (row.declared.type === 'boolean') return id === 'true'
  return row.declared.type === 'enum' ? id : Number(id)
}

/** The value as its row shows it: the text of its option, or the number in its unit. */
export function formatValue(row: SettingRow, value: SettingValue): string {
  const option = row.options.find((one) => one.id === String(value))
  if (option) return option.text
  return typeof value === 'number' ? formatNumber(value, row.listed.unit) : String(value ?? '')
}

function getOptions(listed: ListedSetting, declared: DeclaredSetting): readonly RowOption[] {
  if (listed.options) return listed.options.map((one) => getOption(one, listed.unit))
  return (declared.options ?? []).map((one) => ({ id: one.value, text: one.title ?? one.value }))
}

function getOption(option: ListedOption, unit?: string): RowOption {
  if (typeof option === 'object') return { id: String(option.value), text: option.title, detail: option.detail }
  return { id: String(option), text: typeof option === 'number' ? formatNumber(option, unit) : option }
}

function formatNumber(value: number, unit = ''): string {
  if (unit === 's') return formatSeconds(value)
  const number = value.toLocaleString('en', { maximumFractionDigits: 2 })
  if (unit === '') return number
  return unit === 'ms' ? `${number} ms` : `${number} ${value === 1 ? unit.replace(/s$/, '') : unit}`
}

function formatSeconds(seconds: number): string {
  const units: readonly (readonly [number, string])[] = [
    [604_800, 'week'],
    [86_400, 'day'],
    [3_600, 'hour'],
    [60, 'minute'],
  ]
  for (const [size, name] of units) {
    if (seconds >= size && seconds % size === 0) {
      const count = seconds / size
      return `${count} ${name}${count === 1 ? '' : 's'}`
    }
  }
  return `${seconds} second${seconds === 1 ? '' : 's'}`
}
