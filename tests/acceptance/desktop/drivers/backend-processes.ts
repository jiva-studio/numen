/** The processes of the backend of a plugin in a listing of the processes of the system. */

const PLUGIN_PROGRAM = /^(\d+) \S*\/plugins\/([^/\s]+)\/bin\/[^/\s]+(?:\s|$)/

/** The ids of the processes whose program is the file of the backend of a plugin, as the system lists them. */
export const findBackendPids = (processes: string, backend: string): number[] =>
  processes
    .split('\n')
    .map((line) => /^\s*(\d+)\s+(\S+)/.exec(line))
    .flatMap((found) => (found?.[1] !== undefined && found[2].endsWith(`/bin/${backend}`) ? [Number(found[1])] : []))

const listDescendants = (processes: string, root: number): (string | undefined)[] => {
  const children = new Map<number, number[]>()
  const programs = new Map<number, string>()
  for (const line of processes.split('\n')) {
    const found = /^\s*(\d+)\s+(\d+)\s+(.*)$/.exec(line)
    if (found === null) continue
    const pid = Number(found[1])
    const parent = Number(found[2])
    const siblings = children.get(parent) ?? []
    siblings.push(pid)
    children.set(parent, siblings)
    programs.set(pid, pid + ' ' + found[3])
  }
  const family = new Set<number>([root])
  const pending = [root]
  while (pending.length > 0) {
    const parent = pending.pop()
    if (parent === undefined) break
    for (const pid of children.get(parent) ?? []) {
      if (family.has(pid)) continue
      family.add(pid)
      pending.push(pid)
    }
  }
  family.delete(root)
  return [...family].map((pid) => programs.get(pid))
}

/** Finds the plugin among the descendants of this computer's application process. */
export const findChildBackendPids = (processes: string, root: number, backend: string): number[] =>
  findBackendPids(listDescendants(processes, root).join('\n'), backend)

export interface PluginProcess {
  readonly pid: number
  /** The folder of the plugin. */
  readonly name: string
}

/** Finds the backends of all plugins among the descendants of the application process. */
export const findPlugins = (processes: string, root: number): PluginProcess[] =>
  listDescendants(processes, root).flatMap((line) => {
    const found = PLUGIN_PROGRAM.exec(line ?? '')
    return found?.[1] === undefined || found[2] === undefined ? [] : [{ pid: Number(found[1]), name: found[2] }]
  })
