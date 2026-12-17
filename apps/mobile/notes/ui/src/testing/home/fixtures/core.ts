/**
 * A core held in memory for the phone screen: the two made-up vaults of the phone with their files, notes and
 * relations, the vault it shows, and one vault in Numen Sync. The vaults of Numen Sync are the Sync plugin's, so
 * that one call is stood in for at the edge, in the window's own types.
 */
import { NOTE_RELATION, NOTE_ROLE } from '@numen/core-client'
import { createCoreTransport } from '@numen/core-client/testing'
import { asValue } from '@numen/result'
import { createMobileClients, type MobileClients } from '@/shared/api/clients'
import { READING, VAULTS, type Entry } from './vaults'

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

/** The core of the phone screen and the clients the page reaches it through. */
export function createStoryCore() {
  const vaults: { id: string; name: string; home: string; entries: readonly Entry[] }[] =
    VAULTS.map((vault) => ({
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
  const transport = createCoreTransport({
    notes: {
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
    listRemoteVaults: () => Promise.resolve(asValue([{ ...READING, sizeBytes: 0, vaultId: '' }])),
    suggestVaultPath: (name) =>
      Promise.resolve(asValue({ folder: '/phone', path: `/phone/${name}`, isTaken: false })),
    openRemoteVault: () => {
      openId = addVault(READING.name)
      return Promise.resolve(asValue(openId))
    },
  }
  return { clients: { ...createMobileClients(transport), remoteVaults }, getVault }
}
