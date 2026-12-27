import { createServer } from 'node:http'
import type { AddressInfo } from 'node:net'
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { ENV_STAND_URL, getComposeEnvironment, OwnStack } from './own-stack.js'

const SWEEP_LINE = '{"level":"INFO","msg":"retention sweep","removed":0}\n'
const SLOW_DOWNLOAD = 'exec -T bucket-gate /toxiproxy-cli toxic add --type bandwidth --downstream --toxicName slow --attribute rate=10240 bucket'
const FAST_DOWNLOAD = 'exec -T bucket-gate /toxiproxy-cli toxic remove --toxicName slow bucket'

const formatTraffic = (received: number, sent = 0): string => 'eth0: ' + received + ' 0 0 0 0 0 0 0 ' + sent

const formatStoppedSample = (received: number, sent = 0, queued = 0): string =>
  [
    'State:\tT (stopped)',
    'State:\tT (stopped)',
    'queues',
    '  sl  local_address rem_address st tx_queue:rx_queue tr:tm->when retrnsmt   uid  timeout inode',
    '   0: 00000000:2256 00000000:0000 01 ' + queued.toString(16) + ':00000000',
    'traffic',
    formatTraffic(received, sent),
  ].join('\n')

const createGate = () => {
  let open!: () => void
  const opened = new Promise<void>((resolve) => {
    open = resolve
  })
  return { open, opened }
}

const waitForAbort = (signal: AbortSignal): Promise<string> =>
  new Promise((_resolve, reject) => {
    signal.addEventListener('abort', () => reject(new Error('the traffic probe was cancelled')), { once: true })
  })

interface StandCall {
  readonly method: string
  readonly path: string
  readonly body: unknown
}

interface StandAnswer {
  readonly status: number
  readonly body?: unknown
  readonly text?: string
}

/** A local stand control API that records the calls and answers what the test sets. */
const stand = {
  url: '',
  calls: [] as StandCall[],
  answer: (_call: StandCall): StandAnswer => ({ status: 204 }),
}

const server = createServer((request, response) => {
  const chunks: Buffer[] = []
  request.on('data', (chunk: Buffer) => chunks.push(chunk))
  request.on('end', () => {
    const text = Buffer.concat(chunks).toString('utf8')
    const call = { method: request.method ?? '', path: request.url ?? '', body: text === '' ? undefined : (JSON.parse(text) as unknown) }
    stand.calls.push(call)
    const answer = stand.answer(call)
    response.writeHead(answer.status, { 'Content-Type': 'application/json' })
    response.end(answer.body === undefined ? (answer.text ?? '') : JSON.stringify(answer.body))
  })
})

beforeAll(async () => {
  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve))
  stand.url = 'http://127.0.0.1:' + (server.address() as AddressInfo).port
})

afterAll(async () => {
  await new Promise<void>((resolve, reject) => server.close((error) => (error === undefined ? resolve() : reject(error))))
})

beforeEach(() => {
  stand.calls = []
  stand.answer = (call) => (call.path === '/snapshots' ? { status: 200, body: { id: 'snap1' } } : { status: 204 })
  vi.stubEnv(ENV_STAND_URL, stand.url)
  vi.stubEnv('NUMEN_ACCOUNT_TEST_URL', undefined)
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllEnvs()
})

describe('stand recovery', () => {
  const account = '0000 1111 2222 3333 4444 5555 6666 7777'

  it('binds a purchase to the account through the stand', async () => {
    const stack = new OwnStack('test', vi.fn())

    await stack.bindSubscription(account, 'sub_42')

    expect(stand.calls).toEqual([
      { method: 'POST', path: '/accounts/00001111222233334444555566667777/subscription/bind', body: { subscription: 'sub_42' } },
    ])
  })

  it('ends the subscription of the account the given days ago', async () => {
    const stack = new OwnStack('test', vi.fn())

    await stack.endSubscription(account, 3)

    expect(stand.calls).toEqual([{ method: 'POST', path: '/accounts/00001111222233334444555566667777/subscription/end', body: { days_ago: 3 } }])
  })

  it('ends the entitlements of every account the given days ago', async () => {
    const stack = new OwnStack('test', vi.fn())

    await stack.endEntitlements(2)

    expect(stand.calls.at(-1)).toEqual({ method: 'POST', path: '/entitlements/end', body: { ago_seconds: 172_800 } })
  })

  it('fails with the answer of the stand when it ends no subscription', async () => {
    stand.answer = () => ({ status: 500, text: 'ended 0 subscriptions of the account, want 1' })
    const stack = new OwnStack('test', vi.fn())

    await expect(stack.endSubscription(account, 3)).rejects.toThrow('ended 0 subscriptions of the account, want 1')
  })

  it('restores the newest backup and issues a restore epoch on request', async () => {
    let snapshots = 0
    stand.answer = (call) => (call.path === '/snapshots' ? { status: 200, body: { id: 'snap' + ++snapshots } } : { status: 204 })
    const stack = new OwnStack('test', vi.fn())

    await stack.makeBackup()
    await stack.makeBackup()
    await stack.restoreBackup(false)
    await stack.restoreBackup(true)

    expect(stand.calls.map((call) => call.method + ' ' + call.path)).toEqual([
      'POST /snapshots',
      'POST /snapshots',
      'DELETE /snapshots/snap1',
      'POST /snapshots/snap2/restore',
      'POST /snapshots/snap2/restore',
      'POST /restore-epochs',
    ])
  })

  it('restarts the bucket only after the transfer was interrupted', async () => {
    const traffic = createGate()
    const kill = createGate()
    const killStarted = createGate()
    const commands: string[] = []
    let killed = false
    const stack = new OwnStack('test', async (args, _stdin, options) => {
      if (args.at(-1) === '/proc/net/dev') {
        if (options?.signal === undefined) return formatTraffic(10)
        await traffic.opened
        return formatTraffic(30)
      }
      const command = args.join(' ')
      if (args[3] === 'sh') {
        commands.push('sample stopped bucket')
        return formatStoppedSample(32)
      }
      commands.push(command)
      if (args[0] === 'ps') return killed ? '' : 'bucket'
      if (command === 'kill bucket') {
        killed = true
        killStarted.open()
        await kill.opened
      }
      return ''
    })

    stack.bucketTransfer.breakAfter('file', 'received', 20)
    await stack.bucketTransfer.recordFile('file', 100)
    const recovery = stack.startServer()
    expect(commands).toEqual([])
    traffic.open()
    await killStarted.opened
    const interruption = ['kill -s SIGSTOP bucket', 'sample stopped bucket', 'ps --status running --quiet bucket', 'kill bucket']
    expect(commands).toEqual(interruption)
    kill.open()
    await recovery
    expect(commands).toEqual([...interruption, 'ps --status running --quiet bucket', 'start bucket sync'])
  })

  it('starts the bucket again only after the killed bucket has exited', async () => {
    const commands: string[] = []
    let runningAfterKill = -1
    const stack = new OwnStack('test', async (args, _stdin, options) => {
      if (args.at(-1) === '/proc/net/dev') return formatTraffic(options?.signal === undefined ? 10 : 30)
      if (args[3] === 'sh') return formatStoppedSample(32)
      const command = args.join(' ')
      commands.push(command)
      if (command === 'kill bucket') runningAfterKill = 2
      if (args[0] !== 'ps') return ''
      if (runningAfterKill < 0) return 'bucket'
      return runningAfterKill-- > 0 ? 'bucket' : ''
    })

    stack.bucketTransfer.breakAfter('file', 'received', 20)
    await stack.bucketTransfer.recordFile('file', 100)
    await stack.startServer()

    const ps = 'ps --status running --quiet bucket'
    expect(commands).toEqual(['kill -s SIGSTOP bucket', ps, 'kill bucket', ps, ps, ps, 'start bucket sync'])
  })

  it('fails when the upload reaches its full size before the bucket stops', async () => {
    const commands: string[] = []
    let killed = false
    const stack = new OwnStack('test', async (args, _stdin, options) => {
      if (args.at(-1) === '/proc/net/dev') return formatTraffic(options?.signal === undefined ? 10 : 31)
      if (args[3] === 'sh') return formatStoppedSample(110)
      commands.push(args.join(' '))
      if (args.join(' ') === 'kill bucket') killed = true
      return args[0] === 'ps' && !killed ? 'bucket' : ''
    })

    stack.bucketTransfer.breakAfter('file', 'received', 20)
    await stack.bucketTransfer.recordFile('file', 100)

    await expect(stack.startServer()).rejects.toThrow('the full file could have transferred before the bucket stopped')
    expect(commands).toEqual(['kill -s SIGSTOP bucket', 'ps --status running --quiet bucket', 'kill bucket', 'ps --status running --quiet bucket'])
  })

  it('fails when the stopped bucket has queued the rest of the download', async () => {
    const commands: string[] = []
    let killed = false
    const stack = new OwnStack('test', async (args, _stdin, options) => {
      if (args.at(-1) === '/proc/net/dev') return formatTraffic(0, options?.signal === undefined ? 10 : 36)
      if (args[3] === 'sh') return formatStoppedSample(0, 80, 30)
      commands.push(args.join(' '))
      if (args.join(' ') === 'kill bucket') killed = true
      return args[0] === 'ps' && !killed ? 'bucket' : ''
    })

    await stack.bucketTransfer.recordFile('file', 100)
    stack.bucketTransfer.breakAfter('file', 'sent', 20)

    await expect(stack.startServer()).rejects.toThrow('the full file could have transferred before the bucket stopped')
    expect(commands).toEqual([
      SLOW_DOWNLOAD,
      'kill -s SIGSTOP bucket',
      'ps --status running --quiet bucket',
      'kill bucket',
      'ps --status running --quiet bucket',
      FAST_DOWNLOAD,
    ])
  })

  it('fails when the whole file transferred before the first interruption probe', async () => {
    const commands: string[] = []
    const stack = new OwnStack('test', async (args, _stdin, options) => {
      if (args.at(-1) === '/proc/net/dev') return formatTraffic(0, options?.signal === undefined ? 10 : 110)
      commands.push(args.join(' '))
      return ''
    })

    await stack.bucketTransfer.recordFile('file', 100)
    stack.bucketTransfer.breakAfter('file', 'sent', 20)

    await expect(stack.startServer()).rejects.toThrow('the file transfer reached its full size before the bucket could be stopped')
    expect(commands).toEqual([SLOW_DOWNLOAD, FAST_DOWNLOAD])
  })

  it('reports a timeout and leaves the stand stopped when the transfer never breaks', async () => {
    vi.useFakeTimers()
    const commands: string[] = []
    const stack = new OwnStack('test', async (args, _stdin, options) => {
      if (args.at(-1) === '/proc/net/dev') {
        return options?.signal === undefined ? formatTraffic(10) : waitForAbort(options.signal)
      }
      commands.push(args.join(' '))
      return ''
    })

    await stack.bucketTransfer.recordFile('file', 100)
    stack.bucketTransfer.breakAfter('file', 'received', 20)
    const failure = expect(stack.startServer()).rejects.toThrow('the transfer did not break within 30 seconds')
    await vi.advanceTimersByTimeAsync(30_000)
    await failure
    expect(commands).toEqual([])
  })

  it('cancels a pending interruption during teardown and starts the services', async () => {
    const commands: string[] = []
    let probe: AbortSignal | undefined
    const stack = new OwnStack('test', async (args, _stdin, options) => {
      if (args.at(-1) === '/proc/net/dev') {
        probe = options?.signal
        return probe === undefined ? formatTraffic(10) : waitForAbort(probe)
      }
      commands.push(args.join(' '))
      return ''
    })

    await stack.bucketTransfer.recordFile('file', 100)
    stack.bucketTransfer.breakAfter('file', 'received', 20)
    await stack.resetServer()

    expect(probe?.aborted).toBe(true)
    expect(commands).toEqual(['start bucket sync'])
  })

  it('restarts the proxy of the bucket when a cancelled interruption may have left it slow', async () => {
    const commands: string[] = []
    const stack = new OwnStack('test', async (args, _stdin, options) => {
      if (args.at(-1) === '/proc/net/dev') return formatTraffic(0, 10)
      commands.push(args.join(' '))
      return options?.signal === undefined ? '' : waitForAbort(options.signal)
    })

    await stack.bucketTransfer.recordFile('file', 100)
    stack.bucketTransfer.breakAfter('file', 'sent', 20)
    await stack.resetServer()

    expect(commands).toEqual([SLOW_DOWNLOAD, 'restart --timeout 1 bucket-gate', 'start bucket sync'])
  })

  it('starts the account server where the stand has one and waits until it answers', async () => {
    vi.stubEnv('NUMEN_ACCOUNT_TEST_URL', stand.url)
    const commands: string[] = []
    const stack = new OwnStack('test', async (args) => {
      commands.push(args.join(' '))
      return ''
    })

    await stack.stopAccountServer()
    await stack.resetServer()

    expect(commands).toEqual(['stop --timeout 2 account', 'start bucket sync', 'start account'])
    expect(stand.calls.map((call) => call.path)).toEqual(['/health', '/livez'])
  })

  it('puts the data back from before the first change of every account', async () => {
    let snapshots = 0
    stand.answer = (call) => (call.path === '/snapshots' ? { status: 200, body: { id: 'snap' + ++snapshots } } : { status: 204 })
    const stack = new OwnStack('test', vi.fn())

    await stack.setUsage(1)
    await stack.addUsage(-1)
    await stack.endSessions()
    await stack.resetServer()

    expect(stand.calls.map((call) => call.method + ' ' + call.path)).toEqual([
      'POST /snapshots',
      'POST /usage/set',
      'POST /usage/add',
      'POST /sessions/revoke',
      'GET /health',
      'POST /snapshots/snap1/restore',
      'DELETE /snapshots/snap1',
    ])
  })

  it('removes the backup of the scenario and leaves the data it restored', async () => {
    stand.answer = (call) => (call.path === '/snapshots' ? { status: 200, body: { id: 'snap1' } } : { status: 204 })
    const stack = new OwnStack('test', vi.fn())

    await stack.makeBackup()
    await stack.restoreBackup(false)
    await stack.resetServer()

    expect(stand.calls.map((call) => call.method + ' ' + call.path)).toEqual([
      'POST /snapshots',
      'POST /snapshots/snap1/restore',
      'GET /health',
      'DELETE /snapshots/snap1',
    ])
  })

  it('does not reuse the stand after a restore that did not end', async () => {
    stand.answer = (call) => {
      if (call.path === '/snapshots') return { status: 200, body: { id: 'snap1' } }
      return call.path.endsWith('/restore') ? { status: 500, text: 'the servers did not end' } : { status: 204 }
    }
    const stack = new OwnStack('test', vi.fn())

    await stack.makeBackup()
    await expect(stack.restoreBackup(false)).rejects.toThrow('the servers did not end')

    await expect(stack.resetServer()).rejects.toThrow('a restore of the data of the stand did not end')
  })

  it('reads the new root key after recreating the stand', async () => {
    const commands: string[] = []
    let key = '1'.repeat(64)
    stand.answer = (call) => (call.path === '/root-key' ? { status: 200, body: { root_key: key } } : { status: 204 })
    const stack = new OwnStack('test', async (args) => {
      commands.push(args.join(' '))
      if (args[0] === 'up') key = '2'.repeat(64)
      return ''
    })

    expect(await stack.readRootKey()).toBe('1'.repeat(64))
    await stack.recreateServer()
    expect(await stack.readRootKey()).toBe('2'.repeat(64))
    expect(commands).toEqual(['down --volumes --remove-orphans', 'up --detach --wait --pull never'])
  })

  it('restarts the account server and waits until it is healthy', async () => {
    const commands: string[] = []
    const stack = new OwnStack('test', async (args) => {
      commands.push(args.join(' '))
      return ''
    })

    await stack.restartAccountServer()

    expect(commands).toEqual(['restart --timeout 2 account', 'up --detach --wait --no-deps --pull never account'])
  })

  it('waits until the account server has run the retention sweep of its last start', async () => {
    vi.useFakeTimers()
    const reads: string[] = []
    const compose = async (args: readonly string[]): Promise<string> => {
      if (args[0] === 'ps') return 'c0ffee\n'
      reads.push(args.join(' '))
      return reads.length < 3 ? '{"msg":"server listening"}\n' : SWEEP_LINE
    }
    const readStart = vi.fn().mockResolvedValue('2026-01-02T03:04:05.123456789Z')
    const stack = new OwnStack('test', compose, stand.url, readStart)

    const swept = stack.waitForFirstSweep()
    await vi.advanceTimersByTimeAsync(1_000)
    await swept

    expect(readStart).toHaveBeenCalledWith('c0ffee')
    expect(reads).toEqual(Array(3).fill('logs --no-color --since 2026-01-02T03:04:05.123Z account'))
  })
})

describe('stand removal expiry', () => {
  const target = { vaultId: '1'.repeat(32), fileId: '2'.repeat(32) }

  it('asks the stand to forget exactly the removals of the scenario', async () => {
    const stack = new OwnStack('test', vi.fn())

    await stack.forgetRemovals([target])

    expect(stand.calls.at(-1)).toEqual({ method: 'POST', path: '/removals/forget', body: { files: [{ vault: target.vaultId, file: target.fileId }] } })
  })

  it('fails when the stand did not prune the removals', async () => {
    stand.answer = (call) =>
      call.path === '/snapshots'
        ? { status: 200, body: { id: 'snap1' } }
        : { status: 500, text: 'the prune left 1 records and 1 floors of 1 removals, want 0 and 1' }
    const stack = new OwnStack('test', vi.fn())

    await expect(stack.forgetRemovals([target])).rejects.toThrow('the prune left 1 records')
  })

  it('leaves the server alone when the scenario has no removal', async () => {
    const stack = new OwnStack('test', vi.fn())

    await stack.forgetRemovals([])

    expect(stand.calls).toEqual([])
  })
})

describe('stand compose environment', () => {
  it('publishes the six ports from the port base', () => {
    expect(getComposeEnvironment({ NUMEN_SYNC_PORT_BASE: '18787' })).toMatchObject({
      NUMEN_SYNC_PORT_SERVER: '18787',
      NUMEN_SYNC_PORT_PAYMENT: '18788',
      NUMEN_SYNC_PORT_CONTROL: '18789',
      NUMEN_SYNC_PORT_BUCKET: '18790',
      NUMEN_SYNC_PORT_STAND: '18791',
      NUMEN_SYNC_PORT_ACCOUNT: '18792',
    })
  })

  it('starts the account server again and sends it the payment webhooks when the stand has one', () => {
    const environment = getComposeEnvironment({ NUMEN_SYNC_PORT_BASE: '18787', NUMEN_ACCOUNT_TEST_URL: 'http://127.0.0.1:18792' })
    expect(environment.COMPOSE_PROFILES).toBe('account')
    expect(environment.NUMEN_SYNC_WEBHOOK_PORT).toBe('8792')
  })

  it('runs the sync server alone when the stand has no account server', () => {
    const environment = getComposeEnvironment({ NUMEN_SYNC_PORT_BASE: '18787' })
    expect(environment.COMPOSE_PROFILES).toBeUndefined()
    expect(environment.NUMEN_SYNC_WEBHOOK_PORT).toBeUndefined()
  })
})
