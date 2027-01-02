import type { EditorView } from '@codemirror/view'
import { getFileName } from '@numen/plugin-sdk'
import { getFolder, getImageType, imageExtensions } from '../lib/paths'

interface FileDrop {
  readonly target: string
  readonly paths: readonly string[]
  readonly x: number
  readonly y: number
}

export function createNativeDrop(
  view: EditorView,
  insert: (names: readonly string[], position: number) => void,
) {
  const root = view.root
  const target = root instanceof ShadowRoot ? root.host : view.dom
  let id = ''
  let note = ''
  let vault: string | undefined

  function onDrop(event: Event) {
    const drop = (event as CustomEvent<FileDrop>).detail
    if (!id || drop?.target !== id) return
    const position = view.posAtCoords({ x: drop.x, y: drop.y })
    if (position === null) return
    const names = drop.paths
      .filter((path) => getFolder(path) === getFolder(note) && getImageType(path))
      .map(getFileName)
    if (names.length) insert(names, position)
  }

  function clearTarget() {
    if (!id) return
    target.removeAttribute('data-file-drop-target')
    target.removeAttribute('data-file-drop-id')
    target.removeAttribute('data-file-drop-extensions')
    target.removeEventListener('numen:files-dropped', onDrop)
    id = ''
  }

  function update(path: string, vaultId: string | undefined) {
    if (path === note && vaultId === vault) return
    clearTarget()
    note = path
    vault = vaultId
    if (!path || view.dom.parentElement?.closest('.cm-editor')) return
    id = crypto.randomUUID()
    target.setAttribute('data-file-drop-target', getFolder(path))
    target.setAttribute('data-file-drop-id', id)
    target.setAttribute('data-file-drop-extensions', imageExtensions)
    target.addEventListener('numen:files-dropped', onDrop)
  }
  return { update, dispose: clearTarget }
}
