import type { EditorView } from '@codemirror/view'
import { getFileName, getRenamedPath, type PathRename } from '@numen/plugin-sdk'
import { createLink, getFolder, getImageType, imageExtensions } from '../lib/paths'

interface FileDrop {
  readonly target: string
  readonly paths: readonly string[]
  readonly x: number
  readonly y: number
}

export function createNativeDrop(
  view: EditorView,
  insert: (links: readonly string[], position: number) => void,
) {
  const root = view.root
  const target = root instanceof ShadowRoot ? root.host : view.dom
  let id = ''
  let note = ''
  let movedTo = ''
  let previousFolder: string | undefined
  let vault: string | undefined

  function onDrop(event: Event) {
    const drop = (event as CustomEvent<FileDrop>).detail
    if (!id || drop?.target !== id) return
    const position = view.posAtCoords({ x: drop.x, y: drop.y })
    if (position === null) return
    const folder = getFolder(movedTo || note)
    const links = drop.paths
      .filter((path) => getImageType(path) && [folder, previousFolder].includes(getFolder(path)))
      .map((path) =>
        createLink(getFileName(path), getFolder(path) === folder ? undefined : '/' + path),
      )
    if (links.length) insert(links, position)
  }

  function clearTarget() {
    if (!id) return
    target.removeAttribute('data-file-drop-target')
    target.removeAttribute('data-file-drop-id')
    target.removeAttribute('data-file-drop-extensions')
    target.removeEventListener('numen:files-dropped', onDrop)
    id = ''
    movedTo = ''
    previousFolder = undefined
  }

  function followRenames(renames: readonly PathRename[]) {
    if (!id) return
    const next = getRenamedPath(renames, movedTo || note)
    if (!next) return
    previousFolder ??= getFolder(note)
    movedTo = next
    target.setAttribute('data-file-drop-target', getFolder(next))
  }

  function update(path: string, vaultId: string | undefined) {
    if (path === note && vaultId === vault) return
    if (path && path === movedTo && vaultId === vault) {
      note = path
      movedTo = ''
      return
    }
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
  return { update, followRenames, dispose: clearTarget }
}
