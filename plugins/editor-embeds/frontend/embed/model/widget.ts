import { shallowRef } from 'vue'
import { EditorView, WidgetType } from '@codemirror/view'
import { NOTE_EDITOR, type PluginUi, type PluginVault, type MountedView } from '@numen/plugin-sdk'
import { doc } from '@numen/ui'
import { createProjectedNote } from './projection'
import { t } from '../../lib/t'

export interface Reference {
  readonly name: string
  readonly section: string
  readonly chain: readonly string[]
}

interface Mount {
  observer?: ResizeObserver
  view?: MountedView
}

const mounts = new WeakMap<HTMLElement, Mount>()

export class EmbeddedNote extends WidgetType {
  private readonly isReadOnly = shallowRef(false)

  constructor(
    readonly host: {
      readonly vault: Pick<PluginVault, 'resolveNote'>
      readonly ui: Pick<PluginUi, 'mountView'>
    },
    readonly reference: Reference,
    isReadOnly: boolean,
  ) {
    super()
    this.isReadOnly.value = isReadOnly
  }

  override eq(other: EmbeddedNote): boolean {
    const { name, section, chain } = this.reference
    return (
      name === other.reference.name &&
      section === other.reference.section &&
      chain.length === other.reference.chain.length &&
      chain.every((path, index) => path === other.reference.chain[index]) &&
      this.isReadOnly.value === other.isReadOnly.value
    )
  }

  private async mount(element: HTMLElement): Promise<void> {
    const { name, section, chain } = this.reference
    const path = await this.host.vault.resolveNote?.(chain.at(-1) ?? '', name)
    const mount = mounts.get(element)
    if (!mount) return
    if (!path) {
      element.textContent = `${t('embed.missing')} — ${name}`
      return
    }
    if (chain.includes(path)) {
      element.textContent = `${t('embed.cycle')} — ${name}`
      return
    }
    mount.view = this.host.ui.mountView(NOTE_EDITOR, element, {
      path,
      createNoteView: (note) => createProjectedNote(note, section, chain, this.isReadOnly),
    })
  }

  toDOM(view: EditorView): HTMLElement {
    const element = doc.createElement('div')
    element.className = 'cm-embed'
    element.contentEditable = 'false'
    const mount: Mount = {}
    mounts.set(element, mount)
    if (typeof ResizeObserver !== 'undefined') {
      const observer = new ResizeObserver(() => view.requestMeasure())
      observer.observe(element)
      mount.observer = observer
    }
    this.mount(element).catch(() => {
      if (mounts.has(element))
        element.textContent = `${t('embed.missing')} — ${this.reference.name}`
    })
    return element
  }

  override destroy(element: HTMLElement): void {
    const mount = mounts.get(element)
    mounts.delete(element)
    mount?.observer?.disconnect()
    mount?.view?.dispose()
  }
}
