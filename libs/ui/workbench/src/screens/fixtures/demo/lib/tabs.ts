import { branch, createPane, type Tab, type Workspace } from '@/features/workspace'
import { BOLTZMANN_PATH } from './documents'

export type TabKind = 'files' | 'plex' | 'agent' | 'note' | 'pdf' | 'recording' | 'link' | 'deck'

const FILES_TAB = 'files'
const PLEX_TAB = 'plex'
const AGENT_TAB = 'agent'
const NOTE_TAB = 'note'
const PDF_TAB = 'pdf'
const RECORDING_TAB = 'recording'
const LINK_TAB = 'link'
const DECK_TAB = 'deck'

/** The tabs the window opens with, and the kind each one draws. */
export const DEMO_TABS: readonly (Tab & { readonly kind: TabKind })[] = [
  { id: FILES_TAB, kind: 'files', title: 'Files' },
  { id: PLEX_TAB, kind: 'plex', title: 'Entropy' },
  { id: AGENT_TAB, kind: 'agent', title: 'Agent' },
  { id: NOTE_TAB, kind: 'note', title: 'Entropy' },
  { id: PDF_TAB, kind: 'pdf', title: 'Boltzmann 1877' },
  { id: RECORDING_TAB, kind: 'recording', title: 'Lecture 4' },
  { id: LINK_TAB, kind: 'link', title: 'Feynman 1964' },
  { id: DECK_TAB, kind: 'deck', title: 'Thermodynamics' },
]

/** The paper the pdf tab shows. */
export const PDF_TAB_PATH = BOLTZMANN_PATH

/** The panes the window opens with: the files, the plex and the note tabs, and the agent. */
export function createDemoWorkspace(): Workspace {
  return {
    root: branch(
      'root',
      [
        createPane('main', [FILES_TAB]),
        branch(
          'middle',
          [
            createPane('map', [PLEX_TAB]),
            createPane('note', [NOTE_TAB, PDF_TAB, RECORDING_TAB, LINK_TAB, DECK_TAB], NOTE_TAB),
          ],
          [0.52, 0.48],
        ),
        createPane('aside', [AGENT_TAB]),
      ],
      [0.22, 0.5, 0.28],
    ),
    axis: 'horizontal',
    focus: 'map',
  }
}
