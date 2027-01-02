import { isolateHistory } from '@codemirror/commands'
import { EditorView, ViewPlugin, type ViewUpdate } from '@codemirror/view'
import {
  editorNotePath,
  type NoticeHost,
  type PathRename,
  type VaultAttachments,
  type VaultsHost,
} from '@numen/plugin-sdk'
import { runInBackground } from '@numen/ui'
import { saveImage } from '../api/store'
import { createLink } from '../lib/paths'
import { t } from '../lib/t'
import { pickImages, readTransfer } from './transfer'
import { createNativeDrop } from './nativeDrop'

interface Target {
  readonly note: string
  readonly vault: string | undefined
  from: number
  to: number
}

interface Services {
  readonly isDesktop: boolean
  readonly files: VaultAttachments
  readonly vaults?: VaultsHost | undefined
  readonly notices: NoticeHost
}

function getLink(address: string): string {
  const escaped = address.replace(/[()]/gu, (char) => (char === '(' ? '%28' : '%29'))
  return `![](${escaped})`
}

class Insertion {
  private readonly pending = new Set<Target>()
  private readonly view: EditorView
  private readonly services: Services
  private readonly nativeDrop?: ReturnType<typeof createNativeDrop>

  constructor(view: EditorView, services: Services) {
    this.view = view
    this.services = services
    if (services.isDesktop) {
      this.nativeDrop = createNativeDrop(view, (links, position) => {
        if (this.canInsert()) this.insertLinks(links, position, position)
      })
      this.nativeDrop.update(this.canInsert() ? this.path : '', this.getVault())
    }
  }

  get path(): string {
    return this.view.state.facet(editorNotePath)
  }

  private getVault(): string | undefined {
    return this.services.vaults?.getState().current?.id
  }

  private canInsert(): boolean {
    return !!this.path && !this.view.state.readOnly && this.view.state.facet(EditorView.editable)
  }

  private isCurrent(target: Target): boolean {
    return (
      this.pending.has(target) &&
      this.canInsert() &&
      this.path === target.note &&
      this.getVault() === target.vault
    )
  }

  update(update: ViewUpdate): void {
    this.nativeDrop?.update(this.canInsert() ? this.path : '', this.getVault())
    for (const target of this.pending) {
      if (!this.isCurrent(target)) {
        this.pending.delete(target)
        continue
      }
      target.from = update.changes.mapPos(target.from, 1)
      target.to = Math.max(target.from, update.changes.mapPos(target.to, -1))
    }
  }

  destroy(): void {
    this.pending.clear()
    this.nativeDrop?.dispose()
  }

  followRenames(renames: readonly PathRename[]): void {
    this.nativeDrop?.followRenames(renames)
  }

  private async saveFile(source: File, target: Target): Promise<string> {
    const bytes = new Uint8Array(await source.arrayBuffer())
    const written = await saveImage(
      this.services.files,
      target.note,
      { name: source.name, type: source.type, bytes },
      () => this.isCurrent(target),
    )
    if (!written.ok) throw new Error(t('error.write'))
    return createLink(written.value)
  }

  private async insert(target: Target, sources: readonly (File | string)[]): Promise<void> {
    const links: string[] = []
    let hasFailure = false
    for (const source of sources) {
      if (!this.isCurrent(target)) return
      try {
        links.push(
          typeof source === 'string' ? getLink(source) : await this.saveFile(source, target),
        )
      } catch {
        hasFailure = true
      }
    }
    if (!this.isCurrent(target)) return
    if (hasFailure) this.services.notices.show(t('error.write'), 'error')
    this.insertLinks(links, target.from, target.to)
  }

  private insertLinks(links: readonly string[], from: number, to: number) {
    if (!links.length) return
    const line = this.view.state.doc.lineAt(from)
    const needsBreak = from === line.from && to < line.to
    const insert = links.join('\n') + (needsBreak ? '\n' : '')
    this.view.dispatch({
      changes: { from, to, insert },
      selection: { anchor: from + insert.length },
      annotations: isolateHistory.of('full'),
      userEvent: 'input.paste',
      scrollIntoView: true,
    })
  }

  start(sources: Promise<readonly (File | string)[]>, position?: number): void {
    const selection = this.view.state.selection.main
    const target: Target = {
      note: this.path,
      vault: this.getVault(),
      from: position ?? selection.from,
      to: position ?? selection.to,
    }
    this.pending.add(target)
    const operation = sources.then((items) => this.insert(target, items))
    runInBackground(
      operation.finally(() => this.pending.delete(target)),
      () => {
        if (this.canInsert()) this.services.notices.show(t('error.write'), 'error')
      },
    )
  }

  transfer(event: ClipboardEvent | DragEvent, data: DataTransfer | null): boolean {
    if (!data || !this.canInsert()) return false
    const items = readTransfer(data)
    if (!items.length) return false
    const position =
      'clientX' in event
        ? (this.view.posAtCoords({ x: event.clientX, y: event.clientY }) ?? undefined)
        : undefined
    event.preventDefault()
    if ('clientX' in event) event.stopPropagation()
    this.start(Promise.resolve(items), position)
    return true
  }

  onDragOver(event: DragEvent): boolean {
    const data = event.dataTransfer
    if (!data?.types.includes('Files') || !this.canInsert()) return false
    const items = Array.from(data.items).filter((item) => item.kind === 'file')
    if (items.length && !items.some((item) => !item.type || item.type.startsWith('image/'))) {
      return false
    }
    event.preventDefault()
    event.stopPropagation()
    data.dropEffect = 'copy'
    return true
  }

  choose(): void {
    if (this.canInsert()) this.start(pickImages(this.view.dom.ownerDocument))
  }
}

export function createInsertion(services: Services) {
  const editors = new Set<Insertion>()
  const extension = ViewPlugin.define(
    (view) => {
      const editor = new Insertion(view, services)
      editors.add(editor)
      return {
        update: (update) => editor.update(update),
        destroy: () => {
          editor.destroy()
          editors.delete(editor)
        },
        editor,
      }
    },
    {
      eventHandlers: {
        paste(event) {
          return this.editor.transfer(event, event.clipboardData)
        },
        dragover: function onDragOver(event) {
          return this.editor.onDragOver(event)
        },
        drop(event) {
          return this.editor.transfer(event, event.dataTransfer)
        },
      },
    },
  )
  const choose = (path: string) => {
    const editor = [...editors].find((one) => one.path === path)
    editor?.choose()
  }
  return {
    extension,
    choose,
    followRenames: (renames: readonly PathRename[]) => {
      for (const editor of editors) editor.followRenames(renames)
    },
  }
}
