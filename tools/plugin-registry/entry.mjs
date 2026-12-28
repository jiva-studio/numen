/**
 * The parts of a registry entry read from a plugin's own files, the same for a plugin of this
 * repository and one of another: the manifest's fields, the README and the screenshots.
 */
import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { posix } from 'node:path'
import { toJson } from '@bufbuild/protobuf'
import { GFM, parser } from '@lezer/markdown'
import { ManifestSchema } from '../../libs/shared/protocol/src/numen/v1/manifest_pb.ts'
import { PERMISSION } from '../../libs/plugin/manager/src/vocabulary.ts'

/** The line that ends the introduction of a README. */
export const README_MORE = '<!-- more -->'

/** The id prefix of the plugins Jiva Studio publishes. */
export const OFFICIAL_PREFIX = 'md.numen.'

const SCREENSHOT = /^(.+)-(light|dark)\.webp$/

/** The lucide icon of a plugin whose manifest declares none, by category. */
export const CATEGORY_ICONS = {
  agents: 'bot',
  connections: 'plug',
  engines: 'cpu',
  readers: 'book-open',
  themes: 'palette',
  tools: 'wrench',
  views: 'layout-panel-left',
}

/** The lucide icon of a plugin of no known category that declares no icon. */
export const DEFAULT_ICON = 'puzzle'

const require = createRequire(import.meta.url)

/** Whether `@lucide/vue` has an icon file of the name `name`. */
export const isLucideIcon = (name) => {
  if (typeof name !== 'string' || !/^[a-z0-9-]+$/.test(name)) return false
  try {
    require.resolve(`@lucide/vue/dist/esm/icons/${name}.mjs`)
    return true
  } catch {
    return false
  }
}

/**
 * The lucide icon a plugin is shown with: the icon its manifest declares in `contributes.icon`, else
 * the first icon it declares on a tab kind, a command, a slot or a setting, in that order, else the
 * icon of its category.
 *
 * @param {Record<string, any>} json - the output of `toManifestJson`
 * @returns {string}
 */
export const getIcon = (json) => {
  const contributes = json.contributes ?? {}
  const declared = [contributes.tabKinds, contributes.commands, contributes.slots, json.settings]
    .flatMap((list) => list ?? [])
    .find((one) => one.icon)?.icon
  return contributes.icon ?? declared ?? CATEGORY_ICONS[contributes.category] ?? DEFAULT_ICON
}

const readKnownIcon = (json) => {
  const icon = getIcon(json)
  if (!isLucideIcon(icon)) throw new Error(`${json.id}: "${icon}" is not a lucide icon`)
  return icon
}

const markdown = parser.configure([GFM])

const ABSOLUTE_TARGET = /^(?:[a-z][a-z0-9+.-]*:|\/\/|#)/i

const HTML_TARGET = /\b(src|href)\s*=\s*(["'])([^"']*)\2/gi

/**
 * The URL in the repository of `target`, a link of a README in `origin.folder`, or null when
 * `target` is absolute, an anchor or points above the root of the repository.
 */
const getRepositoryUrl = (target, kind, origin) => {
  if (target === '' || ABSOLUTE_TARGET.test(target)) return null
  const at = target.search(/[?#]/)
  const file = at === -1 ? target : target.slice(0, at)
  const resolved = posix.normalize(
    target.startsWith('/') ? file : posix.join(origin.folder || '.', file),
  )
  if (resolved === '..' || resolved.startsWith('../')) return null
  const path = resolved.replace(/^\/+/, '').replace(/^\.$/, '')
  const suffix = at === -1 ? '' : target.slice(at)
  return `https://github.com/${origin.repo}/${kind}/${origin.ref}/${path}${suffix}`
}

const resolveUrlNode = (text, kind, origin) => {
  const isBracketed = text.startsWith('<') && text.endsWith('>')
  const target = isBracketed ? text.slice(1, -1) : text
  const url = getRepositoryUrl(target, kind, origin)
  if (url === null) return text
  return isBracketed ? `<${url}>` : url
}

const resolveHtml = (text, origin) =>
  text.replace(HTML_TARGET, (whole, name, quote, target) => {
    const url = getRepositoryUrl(target, name.toLowerCase() === 'src' ? 'raw' : 'blob', origin)
    return url === null ? whole : `${name}=${quote}${url}${quote}`
  })

const normalizeLabel = (text) => text.trim().replace(/\s+/g, ' ').toLowerCase()

/** Records the URL and title of a `[label]: url "title"` definition; the first of a label wins. */
const addDefinition = (definitions, reference, source) => {
  const label = reference.getChild('LinkLabel')
  const url = reference.getChild('URL')
  if (label === null || url === null) return
  const name = normalizeLabel(source.slice(label.from + 1, label.to - 1))
  if (definitions.has(name)) return
  const title = reference.getChild('LinkTitle')
  definitions.set(name, {
    url: source.slice(url.from, url.to),
    title: title === null ? null : source.slice(title.from, title.to),
  })
}

/**
 * The edit that writes a reference image, `![alt][label]`, `![alt][]` or `![alt]`, inline with the
 * raw URL of its definition, or null when the definition is missing or needs no change. The
 * definition is left to the links that share it.
 */
const resolveReferenceImage = (image, source, definitions, origin) => {
  const [open, close] = image.getChildren('LinkMark')
  if (close === undefined) return null
  const label = image.getChild('LinkLabel')
  const name =
    label !== null && label.to - label.from > 2
      ? source.slice(label.from + 1, label.to - 1)
      : source.slice(open.to, close.from)
  const definition = definitions.get(normalizeLabel(name))
  if (definition === undefined) return null
  const url = resolveUrlNode(definition.url, 'raw', origin)
  if (url === definition.url) return null
  const title = definition.title === null ? '' : ` ${definition.title}`
  return { from: close.from, to: image.to, text: `](${url}${title})` }
}

/**
 * The README with every relative link and image pointed at the repository it was read from, so
 * the links work wherever the README is shown: a link opens the file on GitHub and an image loads
 * its raw bytes. Code is left as written.
 *
 * @param {string | null} source - the README, or null when the plugin has none
 * @param {{ repo: string, ref: string, folder: string }} origin - the repository as `owner/name`,
 *   the branch, tag or commit read, and the folder of the README in it, '' at the root
 * @returns {string | null}
 */
export const resolveReadmeLinks = (source, origin) => {
  if (source === null) return null
  const edits = []
  const definitions = new Map()
  const referenceImages = []
  markdown.parse(source).iterate({
    enter: (node) => {
      if (node.name === 'URL') {
        const parent = node.node.parent?.name
        if (parent !== 'Link' && parent !== 'Image' && parent !== 'LinkReference') return
        const kind = parent === 'Image' ? 'raw' : 'blob'
        const text = resolveUrlNode(source.slice(node.from, node.to), kind, origin)
        edits.push({ from: node.from, to: node.to, text })
      } else if (node.name === 'LinkReference') {
        addDefinition(definitions, node.node, source)
      } else if (node.name === 'Image' && !node.node.getChild('URL')) {
        referenceImages.push(node.node)
      } else if (node.name === 'HTMLTag' || node.name === 'HTMLBlock') {
        const text = resolveHtml(source.slice(node.from, node.to), origin)
        edits.push({ from: node.from, to: node.to, text })
      }
    },
  })
  for (const image of referenceImages) {
    const edit = resolveReferenceImage(image, source, definitions, origin)
    if (edit !== null) edits.push(edit)
  }
  let text = source
  for (const edit of edits.sort((a, b) => b.from - a.from)) {
    text = text.slice(0, edit.from) + edit.text + text.slice(edit.to)
  }
  return text
}

/**
 * A README split for the catalog: `intro` is the text before `<!-- more -->` and `text` is the
 * whole README, both without the first-level heading the README opens with and without the
 * `<picture>` blocks of its screenshots, which the page shows from the screenshots folder.
 *
 * @param {string | null} source - the README, or null when the plugin has none
 * @returns {{ intro: string, text: string, hasIntro: boolean } | null}
 */
export const splitReadme = (source) => {
  if (source === null) return null
  const text = source
    .replace(/^\s*# [^\n]*\n/, '')
    .replace(/<picture>[\s\S]*?<\/picture>\s*/g, '')
    .trim()
  const at = text.indexOf(README_MORE)
  return {
    intro: (at === -1 ? '' : text.slice(0, at)).trim(),
    text: text.replace(README_MORE, '').trim(),
    hasIntro: at !== -1,
  }
}

/**
 * The screenshots among `names`, paired by name: `overview-light.webp` and `overview-dark.webp`
 * are one screenshot. A name with one of the two is kept with the other left null.
 *
 * @param {string[]} names - file names in the screenshots folder
 * @param {(name: string) => string} getPath - the published path of a file name
 * @returns {{ name: string, light: string | null, dark: string | null }[]} ordered by name
 */
export const pairScreenshots = (names, getPath) => {
  const byName = new Map()
  for (const file of names) {
    const match = SCREENSHOT.exec(file)
    if (!match) continue
    const [, name, appearance] = match
    const pair = byName.get(name) ?? { name, light: null, dark: null }
    pair[appearance] = getPath(file)
    byName.set(name, pair)
  }
  return [...byName.values()].sort((a, b) => a.name.localeCompare(b.name))
}

const getSettings = (settings = []) =>
  settings.map((one) => ({
    key: one.key,
    title: one.title ?? one.key,
    description: one.description ?? '',
  }))

const getCommands = (commands = []) =>
  commands.map((one) => ({ id: one.id, title: one.title ?? one.id }))

const getTabKinds = (tabKinds = []) =>
  tabKinds.map((one) => ({ kind: one.kind, title: one.title ?? one.kind }))

const getFileTypes = (readers = [], tabKinds = []) =>
  readers.flatMap((reader) => {
    const tab = tabKinds.find((one) => one.kind === `reader:${reader.id}`)
    return (reader.contentTypes ?? []).map((contentType) => ({
      contentType,
      title: tab?.title ?? reader.id,
    }))
  })

const getTextKinds = (textKinds = []) =>
  textKinds.map((one) => ({ kind: one.kind, title: one.title ?? one.kind }))

const getThemes = (themes = []) => themes.map((one) => ({ id: one.id, name: one.name ?? one.id }))

const SHARED_COMMANDS = JSON.parse(
  readFileSync(new URL('../../libs/shared/protocol/commands.json', import.meta.url), 'utf8'),
).commands

const getCommandTitle = (id, commands, handlers) => {
  if (id === undefined) return undefined
  return (
    commands.find((one) => one.id === id)?.title ??
    handlers.find((one) => one.command === id)?.title ??
    SHARED_COMMANDS.find((one) => one.id === id)?.title
  )
}

/**
 * The slot entries, each titled by itself, else by the command or the handler of the plugin it
 * runs, else by the shared command it runs.
 */
const getSlots = (slots = [], commands = [], handlers = []) =>
  slots.map((one) => ({
    slot: one.slot,
    title: one.title ?? getCommandTitle(one.command, commands, handlers) ?? '',
    target: one.command ?? one.view ?? one.submenu ?? '',
  }))

const getConnectionTypes = (connectionTypes = []) =>
  connectionTypes.map((one) => ({
    id: one.id,
    title: one.title ?? one.id,
    description: one.description ?? '',
  }))

const getSearchFunctions = (searchFunctions) =>
  (searchFunctions?.functions ?? []).map((one) => ({
    name: one.name,
    description: one.description ?? '',
  }))

const getLicenses = (licenses = []) =>
  licenses.map((one) => ({ id: one.id, title: one.title ?? one.id, description: one.description ?? '' }))

const getLegal = (legal = []) => legal.map((one) => ({ id: one.id, title: one.title, url: one.url }))

const MANAGER_TEXTS = JSON.parse(
  readFileSync(new URL('../../libs/plugin/manager/locales/en.json', import.meta.url), 'utf8'),
)

const CONNECTION_PERMISSION = 'connections:use:'

const describePermission = (permission) => {
  const name = Object.keys(PERMISSION).find((one) => PERMISSION[one] === permission)
  if (name !== undefined) return MANAGER_TEXTS[`permission.${name}`]
  if (permission.startsWith(CONNECTION_PERMISSION)) {
    const operation = permission.slice(CONNECTION_PERMISSION.length)
    return MANAGER_TEXTS['permission.connection'].replace('{operation}', operation)
  }
  return MANAGER_TEXTS['permission.unknown']
}

/** A manifest message in the schema's JSON form. */
export const toManifestJson = (manifest) => toJson(ManifestSchema, manifest)

/**
 * The catalog fields of a manifest in the schema's JSON form. An icon lucide does not have throws.
 *
 * @param {Record<string, any>} json - the output of `toManifestJson`
 * @returns {object} the fields of the entry the manifest gives
 */
export const describeManifest = (json) => {
  const contributes = json.contributes ?? {}
  const licenses = getLicenses(contributes.licenses)
  return {
    id: json.id,
    name: json.name,
    version: json.version,
    description: json.description ?? '',
    category: contributes.category ?? '',
    feature: contributes.feature ?? '',
    icon: readKnownIcon(json),
    targets: json.targets ?? [],
    isOfficial: json.id.startsWith(OFFICIAL_PREFIX),
    isPaid: licenses.length > 0,
    licenses,
    legal: getLegal(json.legal),
    permissions: (json.permissions ?? []).map((id) => ({ id, description: describePermission(id) })),
    settings: getSettings(json.settings),
    commands: getCommands(contributes.commands),
    tabKinds: getTabKinds(contributes.tabKinds),
    fileTypes: getFileTypes(contributes.readers, contributes.tabKinds),
    textKinds: getTextKinds(contributes.textKinds),
    themes: getThemes(contributes.themes),
    slots: getSlots(contributes.slots, contributes.commands, contributes.handlers),
    connectionTypes: getConnectionTypes(contributes.connectionTypes),
    searchFunctions: getSearchFunctions(contributes.searchFunctions),
  }
}

/**
 * The permissions of `entry` that its previous version did not declare. A version seen before keeps
 * the list it had, so the list holds until the next version.
 *
 * @param {{ version: string, permissions: { id: string }[] }} entry - the entry read now
 * @param {{ version: string, permissions: { id: string }[], permissionsAdded?: string[] } | undefined} previous
 * @returns {string[]}
 */
export const listAddedPermissions = (entry, previous) => {
  if (!previous) return []
  if (previous.version === entry.version) return previous.permissionsAdded ?? []
  const before = new Set(previous.permissions.map((one) => one.id))
  return entry.permissions.map((one) => one.id).filter((id) => !before.has(id))
}
