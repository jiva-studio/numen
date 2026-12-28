/**
 * The texts of a manifest a person reads. A manifest holds the key of each, and `locales/en.json` beside it the
 * English sentence.
 */
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

const pickFields = (owner, ...fields) =>
  fields.filter((field) => owner?.[field]).map((field) => ({ owner, field }))

const pickTitles = (list = []) => list.flatMap((one) => pickFields(one, 'title'))

const pickCommand = (command) => [
  ...pickFields(command, 'title'),
  ...pickTitles(command.arguments),
  ...pickFields(command.answers, 'keeps', 'retainedNotice', 'action', 'detail'),
]

const pickConnectionType = (type) =>
  [type, ...(type.fields ?? []), ...(type.rowFields ?? [])].flatMap((one) =>
    pickFields(one, 'title', 'description'),
  )

const pickSetting = (setting) => {
  const options = [
    ...(setting.options ?? []),
    ...Object.values(setting.optionsBy?.options ?? {}).flat(),
  ]
  return [
    ...pickFields(setting, 'title', 'description', 'details'),
    ...options.flatMap((one) => pickFields(one, 'title', 'detail')),
  ]
}

/**
 * The fields of a manifest document, or of the settings of the application, that hold the key of a text.
 *
 * @param {Record<string, any>} document
 * @returns {{ owner: Record<string, string>, field: string }[]}
 */
export const listTextFields = (document) => {
  const contributes = document.contributes ?? {}
  return [
    ...pickFields(document, 'description'),
    ...pickFields(contributes, 'feature'),
    ...(contributes.commands ?? []).flatMap(pickCommand),
    ...(contributes.connectionTypes ?? []).flatMap(pickConnectionType),
    ...(document.settings ?? []).flatMap(pickSetting),
    ...[
      contributes.handlers,
      contributes.slots,
      contributes.slotPoints,
      contributes.tabKinds,
      contributes.textKinds,
      contributes.operations,
      contributes.editor?.extensions,
      document.settingGroups,
      document.settingsTabs,
      document.settingsViews,
    ].flatMap(pickTitles),
  ]
}

/** The English texts of the plugin in folder `dir` by key, none where it has no `locales/en.json`. */
export const readEnglishTexts = (dir) => {
  const file = join(dir, 'locales', 'en.json')
  return existsSync(file) ? JSON.parse(readFileSync(file, 'utf8')) : {}
}

/** A message in the ICU syntax writes a brace that opens no parameter as '{...}'. */
const removeBraceQuotes = (sentence) => sentence.replace(/'(\{[^']*\})'/g, '$1')

/** The document with the English sentence in place of each key; a text that is not a key is kept. */
export const translateDocument = (document, english) => {
  const result = structuredClone(document)
  for (const { owner, field } of listTextFields(result)) {
    const sentence = Object.hasOwn(english, owner[field]) ? english[owner[field]] : undefined
    if (sentence !== undefined) owner[field] = removeBraceQuotes(sentence)
  }
  return result
}
