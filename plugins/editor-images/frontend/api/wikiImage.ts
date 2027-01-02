import { getFileName, type VaultAttachments } from '@numen/plugin-sdk'
import { getFolder, getImageType } from '../lib/paths'

interface Folder {
  readonly children: string[]
  readonly images: string[]
}

async function readFolder(files: VaultAttachments, path: string): Promise<Folder> {
  const children: string[] = []
  const images: string[] = []
  for (const entry of await files.list(path)) {
    if (entry.isFolder) children.push(entry.path)
    else if (getImageType(entry.path)) images.push(entry.path)
  }
  return { children, images }
}

function getDistance(note: string, path: string): number {
  const from = note.split('/')
  const to = path.split('/')
  let common = 0
  while (common < from.length - 1 && common < to.length - 1 && from[common] === to[common]) {
    common++
  }
  return from.length + to.length - 2 * common
}

function getNearestPath(note: string, paths: readonly string[]): string | undefined {
  let nearest: string | undefined
  let distance = Infinity
  for (const path of paths) {
    const current = getDistance(note, path)
    if (current < distance || (current === distance && nearest && path < nearest)) {
      nearest = path
      distance = current
    }
  }
  return nearest
}

/** A single scan serves all open notes. File changes invalidate only the affected folders. */
export function createImageIndex(files: VaultAttachments) {
  let folders = new Map<string, Promise<Folder>>()
  let index: Promise<Map<string, string[]>> | undefined

  async function readIndex() {
    const cache = folders
    const byName = new Map<string, string[]>()
    const pending = ['']
    for (const path of pending) {
      if (cache !== folders) break
      let listing = cache.get(path)
      if (!listing) {
        listing = readFolder(files, path)
        cache.set(path, listing)
      }
      const { children, images } = await listing
      pending.push(...children)
      for (const image of images) {
        const name = getFileName(image)
        const paths = byName.get(name) ?? []
        paths.push(image)
        byName.set(name, paths)
      }
    }
    return byName
  }

  function invalidate(paths?: readonly string[]) {
    index = undefined
    if (!paths?.length) {
      folders = new Map()
      return
    }
    const previous = folders
    folders = new Map(previous)
    for (const path of paths) {
      let parent = getFolder(path)
      while (parent && !previous.has(parent)) parent = getFolder(parent)
      folders.delete(parent)
      if (getImageType(path)) continue
      for (const folder of folders.keys()) {
        if (folder === path || folder.startsWith(path + '/')) folders.delete(folder)
      }
    }
  }

  async function find(note: string, name: string): Promise<string | undefined> {
    const scan = (index ??= readIndex())
    try {
      const byName = await scan
      if (scan !== index) return find(note, name)
      return getNearestPath(note, byName.get(name) ?? [])
    } catch (error) {
      if (scan === index) invalidate()
      throw error
    }
  }

  return { find, invalidate }
}
