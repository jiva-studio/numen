/** The story files of the tree with the Storybook that draws each, and the id Storybook addresses a story by. */
import { readdir, readFile } from 'node:fs/promises'
import { join } from 'node:path'
import { modules, root } from '../shared/modules.mjs'
import { readStoryFile } from './source.mjs'

/**
 * The Storybooks a story is drawn in, each by the folder it is started from:
 * the components' own, the shell's, the phone components', the editor window's, the phone screens', and the plugins',
 * which draws every plugin's frontend and a story of its own.
 */
export const BOOKS = {
  ui: 'libs/ui/components',
  shell: 'libs/ui/workbench',
  phone: 'libs/ui/mobile',
  editor: 'apps/desktop/notes/ui',
  phoneScreens: 'apps/mobile/notes/ui',
  plugins: 'tools/plugin-stories',
}

/**
 * Everywhere a story can be written, and the Storybook that draws it: the
 * hand-written source of every module the repository has, the frontend of
 * every plugin and the source of the plugins' Storybook. Each folder is relative to the repository.
 */
const ROOTS = [
  ...modules.map((one) => ({ at: one.written, book: one.book, only: /./ })),
  { at: 'plugins', book: 'plugins', only: /^[^/]+\/frontend\// },
  { at: `${BOOKS.plugins}/src`, book: 'plugins', only: /./ },
]

/** The story files under `at`, relative to it. */
const listStoryNames = async (at) =>
  (await readdir(at, { recursive: true })).filter(
    (name) => name.endsWith('.stories.ts') && !name.includes('node_modules'),
  )

/** The number of stories the files under `at` declare. */
export const countStories = async (at) => {
  let count = 0
  for (const file of await listStoryNames(at)) {
    const path = join(at, file)
    count += readStoryFile(path, await readFile(path, 'utf8')).stories.length
  }
  return count
}

/** Every story file of the tree at `from`, by absolute path, with the Storybook that draws it. */
export const listStoryFiles = async (from = root) => {
  const found = []
  for (const { at: folder, book, only } of ROOTS) {
    const at = join(from, folder)
    for (const file of await listStoryNames(at)) {
      if (only.test(file)) found.push({ path: join(at, file), book })
    }
  }
  return found
}

/**
 * The id Storybook addresses a story by: the meta's title and the export's name, each cut to
 * lower case and dashes.
 */
export const getStoryId = (title, exportName) => {
  const under = title.toLowerCase().replace(/[^a-z0-9]+/g, '-')
  const words = exportName
    .replace(/([a-z0-9])([A-Z])/g, '$1-$2')
    .replace(/([A-Z])([A-Z][a-z])/g, '$1-$2')
  return `${under}--${words.toLowerCase()}`
}

/**
 * Every story id the tree at `from` declares against the Storybook it is drawn in. An id two
 * Storybooks declare is drawn in `both`, which names neither. Throws on a story file whose title
 * cannot be read, since its stories would be missing from the answer.
 */
export const readStories = async (from = root) => {
  const found = new Map()
  for (const { path, book } of await listStoryFiles(from)) {
    const { title, stories } = readStoryFile(path, await readFile(path, 'utf8'))
    if (!title) throw new Error(`${path} has no literal title in its meta`)
    for (const { name } of stories) {
      const id = getStoryId(title, name)
      const before = found.get(id)
      found.set(id, before && before !== book ? 'both' : book)
    }
  }
  return found
}
