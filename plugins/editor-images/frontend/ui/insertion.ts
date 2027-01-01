import { isolateHistory } from '@codemirror/commands'
import { EditorView, ViewPlugin, type ViewUpdate } from '@codemirror/view'
import {
  editorNotePath,
  type NoticeHost,
  type VaultAttachments,
  type VaultsHost,
} from '@numen/plugin-sdk'
import { runInBackground } from '@numen/ui'
import { saveImage } from '../api/store'
import { createLink } from '../lib/paths'
import { t } from '../lib/t'
import { pickImages, readTransfer } from './transfer'
import { createImagePicker } from './imagePicker'

interface Target {
  readonly note: string
  readonly vault: string | undefined
  from: number
  to: number
}

interface Services {
  readonly isPhone: boolean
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

  constructor(view: EditorView, services: Services) {
    this.view = view
    this.services = services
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
  }

  private async insert(target: Target, sources: readonly (File | string)[]): Promise<void> {
    const isCurrent = () => this.isCurrent(target)
    const links: string[] = []
    for (const source of sources) {
      if (!isCurrent()) return
      if (typeof source === 'string') {
        links.push(getLink(source))
        continue
      }
      const bytes = new Uint8Array(await source.arrayBuffer())
      const written = await saveImage(
        this.services.files,
        target.note,
        {
          name: source.name,
          type: source.type,
          bytes,
        },
        isCurrent,
      )
      if (!written.ok) {
        if (written.error === 'writeFailed') throw new Error(t('error.write'))
        return
      }
      links.push(createLink(written.value))
    }
    if (!links.length || !isCurrent()) return
    const line = this.view.state.doc.lineAt(target.from)
    const needsBreak = target.from === line.from && target.to < line.to
    const insert = links.join('\n') + (needsBreak ? '\n' : '')
    this.view.dispatch({
      changes: { from: target.from, to: target.to, insert },
      selection: { anchor: target.from + insert.length },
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
    this.start(Promise.resolve(items), position)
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
  const picker = createImagePicker((view) => view.plugin(extension)?.editor.choose())
  return { extension: services.isPhone ? [extension, picker] : extension, choose }
}
