/**
 * A core held in memory for the phone screen: the two made-up vaults of the phone with their files, notes and
 * relations, the vault it shows, and one vault in Numen Sync. It finds a note by the words of its prose or its title,
 * joins two notes, makes a note at the top of the vault, joined to the note it is made from, renames a note, tells who listens that
 * the vault changed, and refuses a name a file already has. The vaults of Numen Sync are the Sync plugin's, so that one call is stood in for at the
 * edge, in the window's own types.
 */
import { Code, ConnectError } from '@connectrpc/connect'
import { NOTE_ERROR_CODE, NOTE_ROLE, SEARCH_MODE, type NoteRoleCode } from '@numen/core-client'
import type { StoryHealthItem } from '@/testing/health'
import { createCoreTransport } from '@numen/core-client/testing'
import { asFailure, asValue } from '@numen/result'
import { createMobileClients, type MobileClients } from '@/shared/api/clients'
import type { VaultChangeEvent } from '@numen/plugin-host'
import { findSources, findTitles, getGraph } from './reading'
import { listHistory } from './history'
import { ARCHIVE, VAULTS, type Entry, type StoryVault } from './vaults'

/** The one health item of the phone: the monthly limit is reached. */
export const COMPUTE_LIMIT = {
  pluginId: 'org.example.compute',
  key: 'limit',
  text: 'Monthly limit reached until 1 January 2027',
}

// The values of HealthSeverity of numen.v1.
const SEVERITY_WARNING = 2
const SEVERITY_ERROR = 3

/** Numen Sync stopped: the phone could not sign in, so the round of the notebook failed and the synced vaults are not
 * listed. */
export const SYNC_FAILURE = {
  health: [
    {
      pluginId: 'md.numen.sync',
      key: 'sync-failed',
      severity: SEVERITY_WARNING,
      text: 'Could not sync the vault «Notebook»',
    },
    {
      pluginId: 'md.numen.sync',
      key: 'sign-in-failed',
      severity: SEVERITY_ERROR,
      text: 'Could not sign in',
    },
  ],
  listing:
    'Something went wrong in sync. Try again; if it fails again, look at the log of the plugin.',
}

/** Numen Sync says that the subscription ended. */
export const SUBSCRIPTION_NEEDED: StoryHealthItem = {
  pluginId: 'md.numen.sync',
  key: 'subscription-needed',
  severity: SEVERITY_ERROR,
  text: 'Subscription ended: changes stay on this device',
}

/**
 * What the core of the phone says does not work, why the synced vaults are not listed, whether the first vault of the
 * phone is synced, whether the identity has no backup, the phase of the subscription, and the actions that fail; the
 * monthly limit alone by default.
 */
export interface StoryTrouble {
  readonly hasChatResults?: boolean
  readonly health?: readonly StoryHealthItem[]
  readonly listing?: string
  readonly isVaultSynced?: boolean
  readonly hasNoBackup?: boolean
  readonly subscription?: 'grace' | 'readOnly'
  readonly failing?: readonly ('saveNote' | 'openFile' | 'search' | 'openVault')[]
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

/** The side of a new note that names the note it is made from, by the role it has to that note. */
const SIDES: Partial<Record<NoteRoleCode, 'parents' | 'children' | 'jumps'>> = {
  [NOTE_ROLE.PARENT]: 'children',
  [NOTE_ROLE.CHILD]: 'parents',
  [NOTE_ROLE.JUMP]: 'jumps',
}

/** The side of a note that names the note it is joined to, by the role that note has to it. */
const OWN_SIDES: Partial<Record<NoteRoleCode, 'parents' | 'children' | 'jumps'>> = {
  [NOTE_ROLE.PARENT]: 'parents',
  [NOTE_ROLE.CHILD]: 'children',
  [NOTE_ROLE.JUMP]: 'jumps',
}

/** The core of the phone screen and the clients the page reaches it through. */
export function createStoryCore(
  trouble: StoryTrouble = {},
  onPhone: readonly StoryVault[] = VAULTS,
) {
  const isFailing = (action: NonNullable<StoryTrouble['failing']>[number]): boolean =>
    trouble.failing?.includes(action) ?? false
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
  const renameNote = (from: string, to: string): void => {
    setEntry(from, { path: to, title: getName(to).replace(/\.md$/, ''), folder: getFolder(to) })
    for (const listen of listeners) listen({ paths: [from, to], renamed: [{ from, to }] })
  }
  const transport = createCoreTransport({
    notes: {
      createNote: (request) => addNote(request.title),
      createRelatedNote: (request) => {
        const side = SIDES[request.role]
        return side ? addNote(request.title, { [side]: [request.from] }) : {}
      },
      createNoteConnectionSide: ({ from, to, side }) => {
        const own = side ? OWN_SIDES[side.role] : undefined
        if (!own) return { isInvalid: true }
        const joined = getVault().entries.find((entry) => entry.path === from)?.[own] ?? []
        setEntry(from, { [own]: [...joined, to] })
        for (const listen of listeners) listen({ paths: [from] })
        return {}
      },
      getOpeningNote: () => ({ note: { path: getVault().home } }),
      readNote: (request) => ({
        body: getVault().entries.find((entry) => entry.path === request.path)?.body ?? '',
      }),
      writeNote: (request) => {
        if (isFailing('saveNote')) return { error: NOTE_ERROR_CODE.CONFLICT }
        setEntry(request.path, { body: request.body })
        for (const listen of listeners) listen({ paths: [request.path] })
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
    history: {
      listChanges: (request) => ({
        changes: request.vaultId === 'notebook' ? listHistory(request.before, request.limit) : [],
      }),
    },
    pluginHealth: {
      watchHealth: async function* (_request, context) {
        yield { items: [...(trouble.health ?? [COMPUTE_LIMIT])] }
        await new Promise((resolve) => context.signal.addEventListener('abort', resolve))
      },
    },
    search: {
      searchNames: (request) => ({
        matches: request.kinds.includes('plugin')
          ? []
          : findTitles(getVault().entries, request.query, request.limit),
      }),
      searchText: (request) => {
        if (isFailing('search')) throw new ConnectError('deadline', Code.DeadlineExceeded)
        if (request.mode !== SEARCH_MODE.WORDS) return { results: [] }
        return { results: findSources(getVault().entries, request, !!trouble.hasChatResults) }
      },
    },
    vault: {
      getVaultState: () => ({ id: getVault().id, name: getVault().name }),
    },
    vaultsService: {
      listVaults: () => ({
        vaults: vaults.map(({ id, name }) => ({ id, name, path: `/phone/${name}` })),
      }),
      openVault: (request) => {
        if (isFailing('openVault')) return { error: NOTE_ERROR_CODE.UNREADABLE }
        openId = request.id
        return {}
      },
      addVault: (request) => ({
        vault: { id: addVault(request.name), name: request.name, path: request.path },
      }),
    },
  })
  const synced = vaults
    .slice(0, trouble.isVaultSynced ? 1 : 0)
    .map(({ id, name }) => ({ remoteId: `remote-${id}`, name, sizeBytes: 0, vaultId: id }))
  const remoteVaults: MobileClients['remoteVaults'] = {
    listRemoteVaults: () =>
      Promise.resolve(
        trouble.listing
          ? asFailure({ error: 'failed' as const, message: trouble.listing })
          : asValue([{ ...ARCHIVE, sizeBytes: 0, vaultId: '' }, ...synced]),
      ),
    suggestVaultPath: (name) =>
      Promise.resolve(asValue({ folder: '/phone', path: `/phone/${name}`, isTaken: false })),
    openRemoteVault: () => {
      openId = addVault(ARCHIVE.name)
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
    renameNote,
    listen,
  }
}
