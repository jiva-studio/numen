/** The goroutines of the plugin processes of an application. A Go process prints them all and ends when it gets SIGQUIT. */
import { execFileSync } from 'node:child_process'
import { setTimeout as wait } from 'node:timers/promises'
import { findPluginPids } from './backend-processes.js'

const DUMP_START = 'SIGQUIT: quit'
const POLL_MS = 100
/** The application writes the lines of a dump to its log one after another: no new line for this long is the end of the dump. */
const QUIET_MS = 300
const DUMP_LIMIT_MS = 10_000

interface LogEntry {
  readonly source?: string
  readonly message?: string
  readonly properties?: { readonly plugin?: string }
}

const parseEntry = (line: string): LogEntry => {
  try {
    return JSON.parse(line) as LogEntry
  } catch {
    // The log holds plain lines of the application beside the entries.
    return {}
  }
}

/** The dump of each plugin in the log of the application, by the id of the plugin. */
export const parsePluginDumps = (log: string): Map<string, string> => {
  const dumps = new Map<string, string>()
  for (const line of log.split('\n')) {
    const { source, message, properties } = parseEntry(line)
    const plugin = properties?.plugin
    if (source !== 'plugin' || message === undefined || plugin === undefined) continue
    const dump = dumps.get(plugin)
    if (dump !== undefined) dumps.set(plugin, `${dump}${message}\n`)
    else if (message.startsWith(DUMP_START)) dumps.set(plugin, `${message}\n`)
  }
  return dumps
}

const listProcesses = (): string => execFileSync('ps', ['-A', '-o', 'pid=,ppid=,args='], { encoding: 'utf8' })

const sendSignal = (pid: number, signal: NodeJS.Signals): void => {
  try {
    process.kill(pid, signal)
  } catch (error) {
    // The process may have ended since it was listed.
    if ((error as NodeJS.ErrnoException).code !== 'ESRCH') throw error
  }
}

/** Ends every plugin process of the application with a dump, and returns the dumps from the log of the application. */
export const dumpPlugins = async (application: number, readLog: () => string): Promise<Map<string, string>> => {
  const pids = findPluginPids(listProcesses(), application)
  for (const pid of pids) {
    sendSignal(pid, 'SIGQUIT')
    // A scenario may have stopped the process; a stopped process gets the signal when it goes on.
    sendSignal(pid, 'SIGCONT')
  }
  const limit = Date.now() + DUMP_LIMIT_MS
  let size = -1
  let quietSince = Date.now()
  while (Date.now() < limit) {
    const now = readLog().length
    if (now !== size) quietSince = Date.now()
    size = now
    const isEnded = !findPluginPids(listProcesses(), application).some((pid) => pids.includes(pid))
    if (isEnded && Date.now() - quietSince >= QUIET_MS) break
    await wait(POLL_MS)
  }
  return parsePluginDumps(readLog())
}
