/** What the stories of the headings share: a note with its headings, the view the plugin registers and the node it hangs under. */
import type { Component } from 'vue'
import type { NoteHeading, VaultNotes, WorkspaceHost } from '@numen/plugin-sdk'
import { createMockHostServices, createMockPluginContext } from '@numen/plugin-sdk/testing'
import { activate } from '../index'

export const PATH = 'physics/Entropy.md'

export const SECTIONS: readonly NoteHeading[] = [
  { text: 'What it measures', level: 2, line: 4 },
  { text: "Boltzmann's formula", level: 3, line: 19 },
  { text: 'Gibbs and the ensemble', level: 3, line: 38 },
  { text: 'The arrow of time', level: 2, line: 57 },
  { text: 'Missing information', level: 2, line: 76 },
  { text: "Shannon's H", level: 3, line: 94 },
  { text: 'The demon, and its bookkeeping', level: 2, line: 118 },
]

/** The most headings the setting allows by default. */
export const LIMIT = 6

const WIDTH = 144
const HEIGHT = 36
export const NODE = { x: 0, y: -120, width: WIDTH, height: HEIGHT }

export interface Knobs {
  headings: readonly NoteHeading[]
  onOpen: (path: string, line: number) => void
}

export const createView = (args: Knobs): Component => {
  const context = createMockPluginContext({ pluginId: 'md.numen.views.plex.headings.dropdown' })
  const notes = {
    getHeadings: async () => new Map([[PATH, args.headings]]),
  } as unknown as VaultNotes
  const workspace = {
    files: {
      open: (path: string, options?: { line?: number }) => args.onOpen(path, options?.line ?? -1),
    },
  } as unknown as WorkspaceHost
  activate(context, createMockHostServices({ notes, workspace }))
  return context.getRegisteredSlotViews()[0]!.component as Component
}

export const renderHeadings = (args: Knobs) => ({
  setup: () => {
    const view = createView(args)
    const box = {
      left: `${window.innerWidth / 2 + NODE.x - WIDTH / 2}px`,
      top: `${window.innerHeight / 2 + NODE.y - HEIGHT / 2}px`,
    }
    return { view, box, path: PATH, node: NODE }
  },
  template: `
    <div class="numen" style="position:relative;block-size:100vh;background:var(--numen-surface)">
      <div class="node" :style="{ position:'absolute', inlineSize:'144px', blockSize:'36px', boxSizing:'border-box', left: box.left, top: box.top, border:'var(--numen-stroke) solid var(--numen-rule)', borderRadius:'0.375rem', background:'var(--numen-raised)', color:'var(--numen-ink)', fontFamily:'var(--numen-font-sans)', fontSize:'var(--numen-font-size)', display:'grid', placeItems:'center' }">
        Entropy
        <component :is="view" :path="path" :x="node.x" :y="node.y" :width="node.width" :height="node.height" :scale="1" />
      </div>
    </div>
  `,
})

export const getView = (canvasElement: HTMLElement) =>
  canvasElement.querySelector<HTMLElement>('.headings')!

export const getRows = () => [...document.querySelectorAll('.headings__row')]
