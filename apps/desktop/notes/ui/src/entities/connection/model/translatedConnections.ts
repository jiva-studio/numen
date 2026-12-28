/** The kinds of connection and their uses, with the texts of the manifests in the language of the window. */
import {
  MANIFEST_NAME_KEY,
  getConnectionFieldKey,
  getConnectionTypeKey,
  getManifestText,
  getOperationTitleKey,
  getPluginText,
} from '@numen/plugin-host'
import type {
  ConnectionInfo,
  ConnectionTypeInfo,
  OperationTitles,
  RowOptionList,
} from '../lib/types'

export const translateConnection = (one: ConnectionInfo): ConnectionInfo => ({
  ...one,
  uses: one.uses.map((use) => ({
    ...use,
    pluginName: getManifestText(use.pluginId, MANIFEST_NAME_KEY, use.pluginName),
  })),
})

export const translateConnectionType = (one: ConnectionTypeInfo): ConnectionTypeInfo => {
  const type = one.id.slice(one.id.indexOf('/') + 1)
  const getText = (key: string, english: string) => getManifestText(one.pluginId, key, english)
  const translateFields = (list: 'fields' | 'rowFields') =>
    one[list].map((field) => {
      const place = { type, list, key: field.key }
      return {
        ...field,
        title: getText(getConnectionFieldKey(place, 'title'), field.title),
        description: getText(getConnectionFieldKey(place, 'description'), field.description),
      }
    })
  return {
    ...one,
    pluginName: getText(MANIFEST_NAME_KEY, one.pluginName),
    title: getText(getConnectionTypeKey(type, 'title'), one.title),
    description: getText(getConnectionTypeKey(type, 'description'), one.description),
    fields: translateFields('fields'),
    rowFields: translateFields('rowFields'),
  }
}

/** The core gives the title of an operation without its plugin, so any plugin with a type may name it. */
export const translateOperationTitles = (
  titles: OperationTitles,
  types: readonly ConnectionTypeInfo[],
): OperationTitles =>
  Object.fromEntries(
    Object.entries(titles).map(([name, title]) => [
      name,
      types.reduce(
        (text, one) => getManifestText(one.pluginId, getOperationTitleKey(name), text),
        title,
      ),
    ]),
  )

/** The values of a row field, where the plugin of the connection names some by a key of its locale files. */
export const translateRowOptions = (list: RowOptionList, pluginId: string): RowOptionList => ({
  ...list,
  options: list.options.map((one) => ({ ...one, title: getPluginText(pluginId, one.title, {}) })),
})
