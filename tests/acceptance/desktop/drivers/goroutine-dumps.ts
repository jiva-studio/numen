/**
 * The goroutines of an application and of its plugin processes. The debug server of the application answers with its own
 * and goes on running. A plugin prints its goroutines and ends when it gets SIGQUIT, as every Go process does.
 */
import { execFileSync } from 'node:child_process'
import https from 'node:https'
import { setTimeout as wait } from 'node:timers/promises'
import type { ApplicationLog } from './applications.js'
import { findPluginPids } from './backend-processes.js'

const GOROUTINES_ROUTE = '/numen-debug/goroutines'
const ANSWER_LIMIT_MS = 10_000
const DUMP_START = 'SIGQUIT: quit'
const DUMP_LIMIT_MS = 10_000
/** The application drops lines of a plugin that prints faster than its log is written, so a plugin prints in turns with this pause between them. */
const PAUSE_MS = 5
/** The end of the dump reaches the log of the application a moment after the plugin ended. */
const LOG_DELAY_MS = 200

export interface DumpedApplication {
  readonly baseURL: string
  readonly certificate: Buffer
  readonly pid: number | undefined
  readonly readLog: () => string
}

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

const readApplicationGoroutines = ({ baseURL, certificate }: DumpedApplication): Promise<string> =>
  new Promise((resolve, reject) => {
    const call = https.get(`${baseURL}${GOROUTINES_ROUTE}`, { ca: certificate }, (answer) => {
      let text = ''
      answer.setEncoding('utf8')
      answer.on('data', (chunk: string) => {
        text += chunk
      })
      answer.on('end', () => resolve(text))
      answer.on('error', reject)
    })
    call.setTimeout(ANSWER_LIMIT_MS, () => call.destroy(new Error('the application gave no goroutines in 10 s')))
    call.on('error', reject)
  })

const sendSignal = (pid: number, signal: NodeJS.Signals): boolean => {
  try {
    process.kill(pid, signal)
    return true
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === 'ESRCH') return false
    throw error
  }
}

const printGoroutines = async (pid: number): Promise<void> => {
  const limit = Date.now() + DUMP_LIMIT_MS
  sendSignal(pid, 'SIGQUIT')
  while (Date.now() < limit && sendSignal(pid, 'SIGCONT')) {
    sendSignal(pid, 'SIGSTOP')
    await wait(PAUSE_MS)
  }
  sendSignal(pid, 'SIGCONT')
}

const readPluginGoroutines = async (application: number, readLog: () => string): Promise<Map<string, string>> => {
  const pids = findPluginPids(execFileSync('ps', ['-A', '-o', 'pid=,ppid=,args='], { encoding: 'utf8' }), application)
  // All plugins stop at one moment, so the end of one does not change what the next one shows.
  for (const pid of pids) sendSignal(pid, 'SIGSTOP')
  for (const pid of pids) await printGoroutines(pid)
  await wait(LOG_DELAY_MS)
  return parsePluginDumps(readLog())
}

/** Reads the goroutines of the application and then of each plugin; a failure to read them takes the place of the text. */
export const readGoroutines = async (application: DumpedApplication): Promise<ApplicationLog[]> => {
  const own = { name: 'goroutines', log: await readApplicationGoroutines(application).catch(String) }
  if (application.pid === undefined) return [own]
  const plugins = await readPluginGoroutines(application.pid, application.readLog).catch(
    (error: unknown) => new Map([['plugins', String(error)]]),
  )
  return [own, ...[...plugins].map(([plugin, log]) => ({ name: `${plugin}-goroutines`, log }))]
}
