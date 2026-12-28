/** The kinds of connection, with the texts of the manifests in the language of the window. */
import { getPluginText } from '@numen/plugin-host'
import type { ConnectionTypeInfo, OperationTitles } from '../lib/types'

export const translateConnectionType = (one: ConnectionTypeInfo): ConnectionTypeInfo => {
  const translateTexts = <T extends { readonly title: string; readonly description: string }>(
    item: T,
  ): T => ({
    ...item,
    title: getPluginText(one.pluginId, item.title, {}),
    description: getPluginText(one.pluginId, item.description, {}),
  })
  return {
    ...translateTexts(one),
    fields: one.fields.map(translateTexts),
    rowFields: one.rowFields.map(translateTexts),
  }
}

/** The core gives the title of an operation without its plugin, so any plugin with a type may name it. */
export const translateOperationTitles = (
  titles: OperationTitles,
  types: readonly ConnectionTypeInfo[],
): OperationTitles => {
  const translateTitle = (title: string): string =>
    types
      .map((one) => getPluginText(one.pluginId, title, {}))
      .find((text) => text !== title) ?? title
  return Object.fromEntries(
    Object.entries(titles).map(([name, title]) => [name, translateTitle(title)]),
  )
}
