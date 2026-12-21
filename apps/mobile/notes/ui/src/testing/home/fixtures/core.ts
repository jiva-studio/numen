/**
 * A core held in memory for the phone screen: the two made-up vaults of the phone with their files, notes and
 * relations, the vault it shows, and one vault in Numen Sync. It finds a note by the words of its prose, makes a note
 * at the top of the vault, joined to the note it is made from, tells who listens that the vault changed, and refuses
 * a name a file already has. The vaults of Numen Sync are the Sync plugin's, so that one call is stood in for at the
 * edge, in the window's own types.
 */
import { NOTE_ERROR_CODE, NOTE_RELATION, NOTE_ROLE, type NoteRoleCode } from '@numen/core-client'
import { createCoreTransport } from '@numen/core-client/testing'
import { asFailure, asValue } from '@numen/result'
import { createMobileClients, type MobileClients } from '@/shared/api/clients'
import type { VaultChangeEvent } from '@numen/plugin-host'
import { READING, VAULTS, type Entry, type StoryVault } from './vaults'

/** The one health item of the phone: the chat limit of Numen Compute is reached. */
export const COMPUTE_LIMIT = {
  pluginId: 'org.example.compute',
  key: 'chat-limit',
  text: 'Numen Compute chat limit reached until 1 January 2027',
}

/** A health item of the core in memory; with no severity it reads as an error. */
interface StoryHealthItem {
  readonly pluginId: string
  readonly key: string
  readonly text: string
  readonly severity?: number
}

// The values of HealthSeverity of numen.v1.
const SEVERITY_WARNING = 2
const SEVERITY_ERROR = 3

/** Numen Sync stopped: the phone could not sign in, so the round of the garden failed and the synced vaults are not
 * listed. */
export const SYNC_FAILURE = {
  health: [
    {
      pluginId: 'org.example.sync',
      key: 'round-failed',
      severity: SEVERITY_WARNING,
      text: 'Could not sync the vault «Garden»',
    },
    {
      pluginId: 'org.example.sync',
      key: 'sign-in-failed',
      severity: SEVERITY_ERROR,
      text: 'Could not sign in',
    },
  ],
  listing:
    'Something went wrong in sync. Try again; if it fails again, look at the log of the plugin.',
}

/** What the core of the phone says does not work, and why the synced vaults are not listed; nothing by default. */
export interface StoryTrouble {
  readonly health?: readonly StoryHealthItem[]
  readonly listing?: string
}

const getName = (path: string): string => path.slice(path.lastIndexOf('/') + 1)
const getFolder = (path: string): string => path.slice(0, Math.max(path.lastIndexOf('/'), 0))

function listFolder(vault: { readonly entries: readonly Entry[] }, folder: string) {
  const inside = vault.entries.filter((entry) => entry.path.startsWith(folder ? `${folder}/` : ''))
  const folders = new Set(
    inside
      .map((entry) => entry.path.slice(folder ? folder.length + 1 : 0).split('/'))
      .filter((parts) => parts.length > 1)
      .map((parts) => (folder ? `${folder}/${parts[0] ?? ''}` : (parts[0] ?? ''))),
  )
  return [
    ...[...folders].map((path) => ({ path, name: getName(path), isFolder: true })),
    ...inside
      .filter((entry) => getFolder(entry.path) === folder)
      .map((entry) => ({
        path: entry.path,
        name: getName(entry.path),
        isNote: entry.path.endsWith('.md'),
        isAbsent: entry.isAbsent ?? false,
      })),
  ]
}

function getSides(entries: readonly Entry[], focus: string) {
  const entry = entries.find((one) => one.path === focus)
  const findReferrers = (side: 'parents' | 'children' | 'jumps') =>
    entries.filter((one) => one[side]?.includes(focus)).map((one) => one.path)
  const join = (own: readonly string[] | undefined, other: readonly string[]) => [
    ...new Set([...(own ?? []), ...other]),
  ]
  return {
    parents: join(entry?.parents, findReferrers('children')),
    children: join(entry?.children, findReferrers('parents')),
    jumps: join(entry?.jumps, findReferrers('jumps')),
  }
}

function getGraph(entries: readonly Entry[], focus: string) {
  if (!entries.some((entry) => entry.path === focus)) return {}
  const toNote = (path: string) => ({
    path,
    title: entries.find((entry) => entry.path === path)?.title ?? path,
  })
  const { parents, children, jumps } = getSides(entries, focus)
  return {
    focus: toNote(focus),
    relatedNotes: [
      ...parents.map((path) => ({ note: toNote(path), relation: NOTE_RELATION.PARENT })),
      ...children.map((path) => ({ note: toNote(path), relation: NOTE_RELATION.CHILD })),
      ...jumps.map((path) => ({ note: toNote(path), relation: NOTE_RELATION.JUMP })),
    ],
    noteConnections: [
      ...parents.map((path) => ({ first: path, second: focus, role: NOTE_ROLE.CHILD })),
      ...children.map((path) => ({ first: focus, second: path, role: NOTE_ROLE.CHILD })),
      ...jumps.map((path) => ({ first: path, second: focus, role: NOTE_ROLE.JUMP })),
    ],
  }
}

function findText(entries: readonly Entry[], query: string) {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  return entries
    .filter(
      (entry) =>
        words.length > 0 && words.every((word) => entry.body?.toLowerCase().includes(word)),
    )
    .map((entry) => ({ path: entry.path, text: entry.body ?? '' }))
}

/** The side of a new note that names the note it is made from, by the role it has to that note. */
const SIDES: Partial<Record<NoteRoleCode, 'parents' | 'children' | 'jumps'>> = {
  [NOTE_ROLE.PARENT]: 'children',
  [NOTE_ROLE.CHILD]: 'parents',
  [NOTE_ROLE.JUMP]: 'jumps',
}

/** The core of the phone screen and the clients the page reaches it through. */
export function createStoryCore(
  trouble: StoryTrouble = {},
  onPhone: readonly StoryVault[] = VAULTS,
) {
  const listeners = new Set<(event: VaultChangeEvent) => void>()
  const vaults: { id: string; name: string; home: string; entries: readonly Entry[] }[] =
    onPhone.map((vault) => ({
      ...vault,
    }))
  const addVault = (name: string): string => {
    const id = `vault-${vaults.length + 1}`
    vaults.push({ id, name, home: '', entries: [] })
    return id
  }
  let openId = vaults[0]?.id ?? ''
  const getVault = () => vaults.find((vault) => vault.id === openId) ?? vaults[0]
  const setEntry = (path: string, change: Partial<Entry>): void => {
    const vault = getVault()
    vault.entries = vault.entries.map((entry) =>
      entry.path === path ? { ...entry, ...change } : entry,
    )
  }
  const addNote = (title: string, link: Partial<Entry> = {}) => {
    const path = `${title}.md`
    const vault = getVault()
    if (vault.entries.some((entry) => entry.path === path))
      return { error: NOTE_ERROR_CODE.ALREADY_EXISTS }
    vault.entries = [...vault.entries, { path, title, folder: '', kind: 'text', body: '', ...link }]
    for (const listen of listeners) listen({ paths: [path] })
    return { path }
  }
  const transport = createCoreTransport({
    notes: {
      createNote: (request) => addNote(request.title),
      createRelatedNote: (request) => {
        const side = SIDES[request.role]
        return side ? addNote(request.title, { [side]: [request.from] }) : {}
      },
      getOpeningNote: () => ({ note: { path: getVault().home } }),
      readNote: (request) => ({
        body: getVault().entries.find((entry) => entry.path === request.path)?.body ?? '',
      }),
      writeNote: (request) => {
        setEntry(request.path, { body: request.body })
        return {}
      },
      listRelatedNotes: (request) => ({
        graphs: request.paths.map((path) => getGraph(getVault().entries, path)),
      }),
    },
    files: {
      listFiles: (request) => ({ entries: listFolder(getVault(), request.path) }),
      fetchFile: (request) => {
        setEntry(request.path, { isAbsent: false })
        return {}
      },
    },
    pluginHealth: {
      watchHealth: async function* (_request, context) {
        yield { items: [...(trouble.health ?? [COMPUTE_LIMIT])] }
        await new Promise((resolve) => context.signal.addEventListener('abort', resolve))
      },
    },
    search: {
      searchText: (request) => ({ results: findText(getVault().entries, request.query) }),
    },
    vault: {
      getVaultState: () => ({ id: getVault().id, name: getVault().name }),
    },
    vaultsService: {
      listVaults: () => ({
        vaults: vaults.map(({ id, name }) => ({ id, name, path: `/phone/${name}` })),
      }),
      openVault: (request) => {
        openId = request.id
        return {}
      },
      addVault: (request) => ({
        vault: { id: addVault(request.name), name: request.name, path: request.path },
      }),
    },
  })
  const remoteVaults: MobileClients['remoteVaults'] = {
    listRemoteVaults: () =>
      Promise.resolve(
        trouble.listing
          ? asFailure({ error: 'failed' as const, message: trouble.listing })
          : asValue([{ ...READING, sizeBytes: 0, vaultId: '' }]),
      ),
    suggestVaultPath: (name) =>
      Promise.resolve(asValue({ folder: '/phone', path: `/phone/${name}`, isTaken: false })),
    openRemoteVault: () => {
      openId = addVault(READING.name)
      return Promise.resolve(asValue(openId))
    },
    removeVaultCopy: () => Promise.resolve(asValue(undefined)),
  }
  const listen = (handler: (event: VaultChangeEvent) => void): (() => void) => {
    listeners.add(handler)
    return () => listeners.delete(handler)
  }
  return {
    clients: { ...createMobileClients(transport), remoteVaults },
    transport,
    getVault,
    listen,
  }
}
