/**
 * The commands of the editor as a window collects them from its features, for a test that reads
 * the rows. Nothing runs them, so the window they use does nothing.
 */
import { collectFeatureCommands } from '@/app/window/createFeatureCommands'
import type { Command } from '@/entities/command'
import type { Notes } from '@/shared/model/command'
import { createNoteWriter } from '@/entities/note'
import { useCloudVaults } from '@/entities/vault'
import { createPickerSession } from '@/features/command-palette'
import { WORDS } from '@/shared/ui/words'
import { createAnsweredApi } from './coreAnswers'

const discard = (): void => undefined

const NO_NOTES: Notes = {
  getTabAt: () => null,
  getPath: (id) => id,
  isAsking: () => false,
  flushPending: () => Promise.resolve(),
  close: discard,
  openFile: discard,
}

/** A window whose tabs hold nothing and whose core answers no call. */
export const createEmptyWindow = (
  api = createAnsweredApi({}),
): Parameters<typeof collectFeatureCommands>[0] => ({
  notes: {
    files: api.vault.file,
    renameNote: api.vault.note.renameNote,
    making: createNoteWriter(
      { createNote: api.vault.note.createNote, relations: api.vault.relations },
      discard,
    ),
    notes: NO_NOTES,
    navigator: {
      travel: () => Promise.resolve(),
      leave: () => Promise.resolve(),
      getOpeningNote: () => '',
      showTab: discard,
    },
    writeMessage: discard,
  },
  files: {
    files: api.vault.file,
    downloads: api.vault.downloads,
    notes: NO_NOTES,
    writeMessage: discard,
  },
  vaults: {
    vaults: api.vault.vaults,
    clearTrash: api.vault.file.emptyTrash,
    cloud: {
      known: useCloudVaults(api.vault.remoteVaults),
      remote: api.vault.remoteVaults,
      ask: createPickerSession(),
    },
    setVaultName: discard,
    reload: discard,
    writeMessage: discard,
  },
  tabs: {
    tabLinks: {
      tabs: [],
      windows: [],
      linkTabs: discard,
      unlinkTab: discard,
      getGroupOf: () => null,
    },
    tabs: { getTabs: () => [], getKind: () => undefined, isLinkable: () => false },
    moves: { isTabAsking: () => false, detachTabInPlace: discard, moveTab: discard },
  },
  versions: {
    runDeclaredHandler: api.plugins.declaredCommands.runDeclaredHandler,
    listItems: () => Promise.resolve([]),
    writeMessage: discard,
  },
  plugins: { enablePlugin: () => Promise.resolve(), writeMessage: discard },
})

/** Every command of the editor in the order the palette draws them. */
export const createAppCommands = (agent?: string): readonly Command[] =>
  collectFeatureCommands(createEmptyWindow(), WORDS, agent).commands
