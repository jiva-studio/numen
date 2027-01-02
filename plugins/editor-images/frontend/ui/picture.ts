import {
  getImageType,
  isWebAddress,
  type EditorRenderer,
  type VaultAttachments,
} from '@numen/plugin-sdk'
import { runInBackground } from '@numen/ui'
import { resolvePath } from '../lib/paths'
import { resolveWikiImage } from '../api/wikiImage'
import { readImage } from '../lib/image'
import { t } from '../lib/t'

type Refresh = () => void

function showLocalImage(
  files: VaultAttachments,
  path: string,
  target: { picture: HTMLImageElement; signal: AbortSignal },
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
  const load = async () => {
    const result = await files.readBytes(path)
    if (isDisposed || signal.aborted || needsRefresh) return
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
        if (!needsRefresh && !isDisposed && !signal.aborted) throw error
        finish()
      }),
      () => {
        isReading = false
        release()
        picture.removeAttribute('src')
        picture.classList.add('cm-picture-lost')
      },
    )
  }
  const listeners = refreshes.get(path) ?? new Set<Refresh>()
  listeners.add(refresh)
  refreshes.set(path, listeners)
  refresh()
  return {
    dispose: () => {
      isDisposed = true
      release()
      listeners.delete(refresh)
      if (!listeners.size) refreshes.delete(path)
    },
  }
}

export function createPictures(files: VaultAttachments | undefined) {
  const refreshes = new Map<string, Set<Refresh>>()
  const renderer: EditorRenderer = {
    node: 'Image',
    display: 'inline',
    canRender: (input) => readImage(input.source).ok,
    render: async (input, element, signal) => {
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
      if (!files) throw new Error(t('error.read'))
      const path = image.value.isWiki
        ? await resolveWikiImage(files, input.path, address, signal)
        : resolvePath(input.path, address)
      if (signal.aborted) return
      if (!path.ok) throw new Error(t('error.read'))
      return showLocalImage(files, path.value, { picture, signal }, refreshes)
    },
  }
  const refresh = (paths?: readonly string[]) => {
    for (const [path, listeners] of refreshes) {
      if (!paths?.length || paths.includes(path)) {
        for (const listener of listeners) listener()
      }
    }
  }
  return { renderer, refresh }
}
