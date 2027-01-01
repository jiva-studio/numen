import { shallowRef } from 'vue'
import { EditorView, WidgetType } from '@codemirror/view'
import { NOTE_EDITOR, type HostServices, type MountedView } from '@numen/plugin-sdk'
import { doc } from '@numen/ui'
import { projectNote } from './projection'
import { t } from '../../lib/t'

export interface Reference {
  readonly name: string
  readonly section: string
  readonly chain: readonly string[]
}

export class EmbeddedNote extends WidgetType {
  private readonly isReadOnly = shallowRef(false)
  private readonly mounted = new WeakMap<HTMLElement, MountedView>()
  private readonly observers = new WeakMap<HTMLElement, ResizeObserver>()
  private readonly active = new WeakSet<HTMLElement>()

  constructor(
    readonly host: HostServices,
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
    if (!this.active.has(element)) return
    if (!path) {
      element.textContent = `${t('embed.missing')} — ${name}`
      return
    }
    if (chain.includes(path)) {
      element.textContent = `${t('embed.cycle')} — ${name}`
      return
    }
    const mounted = this.host.ui.mountView(NOTE_EDITOR, element, {
      path,
      project: (note) => projectNote(note, section, chain, this.isReadOnly),
    })
    this.mounted.set(element, mounted)
  }

  toDOM(view: EditorView): HTMLElement {
    const element = doc.createElement('div')
    element.className = 'cm-embed'
    element.contentEditable = 'false'
    this.active.add(element)
    if (typeof ResizeObserver !== 'undefined') {
      const observer = new ResizeObserver(() => view.requestMeasure())
      observer.observe(element)
      this.observers.set(element, observer)
    }
    this.mount(element).catch(() => {
      if (this.active.has(element))
        element.textContent = `${t('embed.missing')} — ${this.reference.name}`
    })
    return element
  }

  override destroy(element: HTMLElement): void {
    this.active.delete(element)
    this.observers.get(element)?.disconnect()
    this.mounted.get(element)?.dispose()
  }
}
