/**
 * The goroutines of an application and of its plugin processes, on Linux. The debug server of the application answers with
 * its own. A plugin prints its goroutines to stderr and ends when it gets SIGQUIT, as every Go process does.
 */
import { execFileSync, spawn } from 'node:child_process'
import fs from 'node:fs'
import https from 'node:https'
import { text } from 'node:stream/consumers'
import type { ApplicationLog } from './applications.js'
import { findPlugins } from './backend-processes.js'

const GOROUTINES_ROUTE = '/numen-debug/goroutines'
const ANSWER_LIMIT_MS = 10_000
/** A program a plugin started can hold the stderr of the plugin open after the plugin ended. */
const DUMP_LIMIT_MS = 5_000

export interface DumpedApplication {
  readonly baseURL: string
  readonly certificate: Buffer
  readonly pid: number | undefined
}

const readApplicationGoroutines = ({ baseURL, certificate }: DumpedApplication): Promise<string> =>
  new Promise((resolve, reject) => {
    const call = https.get(`${baseURL}${GOROUTINES_ROUTE}`, { ca: certificate }, (answer) => {
      let body = ''
      answer.setEncoding('utf8')
      answer.on('data', (chunk: string) => {
        body += chunk
      })
      answer.on('end', () => resolve(body))
      answer.on('error', reject)
    })
    call.setTimeout(ANSWER_LIMIT_MS, () => call.destroy(new Error('the application gave no goroutines in 10 s')))
    call.on('error', reject)
  })

const readPluginGoroutines = async (pid: number): Promise<string> => {
  const stderr = fs.openSync(`/proc/${pid}/fd/2`, 'r')
  const reader = spawn('cat', { stdio: [stderr, 'pipe', 'ignore'], timeout: DUMP_LIMIT_MS })
  fs.closeSync(stderr)
  process.kill(pid, 'SIGQUIT')
  // A scenario may have stopped the process; a stopped process gets the signal when it goes on.
  process.kill(pid, 'SIGCONT')
  return text(reader.stdout)
}

const readAllPluginGoroutines = async (application: number): Promise<ApplicationLog[]> => {
  const processes = execFileSync('ps', ['-A', '-o', 'pid=,ppid=,args='], { encoding: 'utf8' })
  // The application reads the stderr of its plugins and drops lines when many come at once, so it stops while they are read here.
  process.kill(application, 'SIGSTOP')
  try {
    return await Promise.all(
      findPlugins(processes, application).map(async ({ pid, name }) => ({
        name: `${name}-goroutines`,
        log: await readPluginGoroutines(pid).catch(String),
      })),
    )
  } finally {
    process.kill(application, 'SIGCONT')
  }
}

/** Reads the goroutines of the application and then of each plugin; a failure to read them takes the place of the text. */
export const readGoroutines = async (application: DumpedApplication): Promise<ApplicationLog[]> => {
  const own = { name: 'goroutines', log: await readApplicationGoroutines(application).catch(String) }
  if (application.pid === undefined) return [own]
  const plugins = await readAllPluginGoroutines(application.pid).catch((error: unknown) => [
    { name: 'plugin-goroutines', log: String(error) },
  ])
  return [own, ...plugins]
}
