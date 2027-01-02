import {
  getFileName,
  isWebAddress,
  type EditorRenderer,
  type VaultAttachments,
} from '@numen/plugin-sdk'
import { runInBackground } from '@numen/ui'
import { getImageType, resolvePath } from '../lib/paths'
import { createImageIndex } from '../api/wikiImage'
import { readImage, resolveWikiPath, type Image } from '../lib/image'
import { t } from '../lib/t'

type Refresh = () => void

function getSource(image: Image, note: string, index: ReturnType<typeof createImageIndex>) {
  const { address, isWiki } = image
  const path = isWiki
    ? resolveWikiPath(address.startsWith('.') ? note : '', address)
    : resolvePath(note, address)
  if (!path.ok) throw new Error(t('error.read'))
  if (isWiki && !address.includes('/')) {
    return { key: path.value, path: () => index.find(note, path.value) }
  }
  return { key: path.value, path: path.value }
}

function showLocalImage(
  files: VaultAttachments,
  source: { key: string; path: string | (() => Promise<string | undefined>) },
  target: { picture: HTMLImageElement; signal: AbortSignal; source: string },
  refreshes: Map<string, Set<Refresh>>,
) {
  const { picture, signal } = target
  let url: string | undefined
  let isDisposed = false
  let isReading = false
  let needsRefresh = false
  const release = () => {
    if (url) URL.revokeObjectURL(url)
    url = undefined
  }
  const isOvertaken = () => isDisposed || signal.aborted || needsRefresh
  const load = async () => {
    const path = typeof source.path === 'string' ? source.path : await source.path()
    if (isOvertaken()) return
    if (!path) throw new Error(t('error.read'))
    const result = await files.readBytes(path)
    if (isOvertaken()) return
    if (!result.ok) throw new Error(t('error.read'))
    release()
    const bytes = new Uint8Array(result.value)
    url = URL.createObjectURL(new Blob([bytes], { type: getImageType(path) ?? '' }))
    picture.src = url
  }
  const refresh = () => {
    if (isDisposed || signal.aborted) return
    if (isReading) {
      needsRefresh = true
      return
    }
    isReading = true
    needsRefresh = false
    const finish = () => {
      isReading = false
      if (needsRefresh) refresh()
    }
    runInBackground(
      load().then(finish, (error: unknown) => {
        if (!isOvertaken()) throw error
        finish()
      }),
      () => {
        isReading = false
        release()
        picture.removeAttribute('src')
        picture.alt = target.source
        picture.classList.add('cm-picture-lost')
      },
    )
  }
  const listeners = refreshes.get(source.key) ?? new Set<Refresh>()
  listeners.add(refresh)
  refreshes.set(source.key, listeners)
  refresh()
  return {
    dispose: () => {
      isDisposed = true
      release()
      listeners.delete(refresh)
      if (!listeners.size) refreshes.delete(source.key)
    },
  }
}

function isInMovedFolder(key: string, folders: readonly string[]): boolean {
  return (
    folders.length > 0 && (!key.includes('/') || folders.some((path) => key.startsWith(path + '/')))
  )
}

export function createPictures(files: VaultAttachments | undefined) {
  const refreshes = new Map<string, Set<Refresh>>()
  const index = files && createImageIndex(files)
  const renderer: EditorRenderer = {
    node: 'Image',
    display: 'inline',
    canRender: (input) => readImage(input.source).ok,
    render: (input, element, signal) => {
      const image = readImage(input.source)
      if (!image.ok) return
      const { address, alt, width } = image.value
      const picture = element.ownerDocument.createElement('img')
      picture.alt = alt
      picture.loading = 'lazy'
      picture.style.maxWidth = '100%'
      picture.style.height = 'auto'
      picture.style.display = 'block'
      picture.style.borderRadius = 'var(--numen-radius)'
      if (width) picture.width = width
      element.classList.add('cm-picture')
      element.append(picture)
      picture.addEventListener('load', () => {
        picture.alt = alt
        picture.classList.remove('cm-picture-lost')
      })
      picture.addEventListener('error', () => {
        picture.alt = input.source
        picture.classList.add('cm-picture-lost')
      })
      if (isWebAddress(address)) {
        picture.referrerPolicy = 'no-referrer'
        picture.src = address
        return
      }
      if (!files || !index) throw new Error(t('error.read'))
      const source = getSource(image.value, input.path, index)
      return showLocalImage(files, source, { picture, signal, source: input.source }, refreshes)
    },
  }
  function refresh(paths: readonly string[] = [], renamed: readonly string[] = []) {
    const changed = paths.filter((path) => getImageType(path) || refreshes.has(path))
    const folders = renamed.filter((path) => !getImageType(path))
    if (paths.length && !changed.length && !folders.length) return
    index?.invalidate([...changed, ...folders])
    notifyPictures(changed, folders)
  }

  function notifyPictures(changed: readonly string[], folders: readonly string[]) {
    const keys = new Set(changed.flatMap((path) => [path, getFileName(path)]))
    const refreshAll = !changed.length && !folders.length
    for (const [key, listeners] of refreshes) {
      if (refreshAll || keys.has(key) || isInMovedFolder(key, folders)) {
        for (const listener of listeners) listener()
      }
    }
  }
  return { renderer, refresh }
}
