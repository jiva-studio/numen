/** The processes of the backend of a plugin in a listing of the processes of the system. */

const PLUGIN_PROGRAM = /\/plugins\/[^/]+\/bin\/[^/]+$/

const findProgramPids = (processes: string, isWanted: (program: string) => boolean): number[] =>
  processes
    .split('\n')
    .map((line) => /^\s*(\d+)\s+(\S+)/.exec(line))
    .flatMap((found) => (found?.[1] !== undefined && isWanted(found[2]) ? [Number(found[1])] : []))

/** The ids of the processes whose program is the file of the backend of a plugin, as the system lists them. */
export const findBackendPids = (processes: string, backend: string): number[] =>
  findProgramPids(processes, (program) => program.endsWith(`/bin/${backend}`))

/** Lists the descendants of the process, each as its id and its program. */
const listDescendants = (processes: string, root: number): string => {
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
  return [...family].map((pid) => programs.get(pid)).join('\n')
}

/** Finds the plugin among the descendants of this computer's application process. */
export const findChildBackendPids = (processes: string, root: number, backend: string): number[] =>
  findBackendPids(listDescendants(processes, root), backend)

/** Finds the backends of all plugins among the descendants of the application process. */
export const findPluginPids = (processes: string, root: number): number[] =>
  findProgramPids(listDescendants(processes, root), (program) => PLUGIN_PROGRAM.test(program))
