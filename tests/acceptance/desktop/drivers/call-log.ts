/** The calls a window sent to the application and to the backends of its plugins, for a failed scenario. */
import type { Page, Request } from 'playwright/test'

/** `/numen.v1.VaultsService/ListVaults` of the application, `/md.numen.sync/GetStatus` of a plugin. */
const CALL_PATH = /^\/\w+(?:\.[\w-]+)+\/\w+$/

interface Call {
  readonly path: string
  readonly startedAt: Date
  status?: number
  endedAt?: Date
  error?: string
}

const isCall = (request: Request): boolean =>
  ['POST', 'PUT'].includes(request.method()) && CALL_PATH.test(new URL(request.url()).pathname)

const formatTime = (time: Date): string => time.toISOString().slice(11, 23)

const formatCall = ({ path, startedAt, status, endedAt, error }: Call): string => {
  const end = endedAt === undefined ? 'not ended   ' : formatTime(endedAt)
  return [formatTime(startedAt), end, status ?? 'no answer', path.slice(1), error].filter((part) => part !== undefined).join('  ')
}

export class CallLog {
  private readonly calls: Call[] = []
  private readonly open = new Map<Request, Call>()

  follow(page: Page): void {
    page.on('request', (request) => {
      if (!isCall(request)) return
      const call: Call = { path: new URL(request.url()).pathname, startedAt: new Date() }
      this.calls.push(call)
      this.open.set(request, call)
    })
    page.on('response', (response) => {
      const call = this.open.get(response.request())
      if (call !== undefined) call.status = response.status()
    })
    page.on('requestfinished', (request) => this.end(request))
    page.on('requestfailed', (request) => this.end(request, request.failure()?.errorText))
  }

  /** One line for each call in the order they started: the start and the end in UTC, the status of the answer, the call and its failure. */
  format(): string {
    return this.calls.map((call) => `${formatCall(call)}\n`).join('')
  }

  private end(request: Request, error?: string): void {
    const call = this.open.get(request)
    if (call === undefined) return
    call.endedAt = new Date()
    call.error = error
    this.open.delete(request)
  }
}
