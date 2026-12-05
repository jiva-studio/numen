import { afterEach, describe, expect, it, vi } from 'vitest'
import { OwnStack } from './own-stack.js'

const SWEEP_LINE = '{"level":"INFO","msg":"retention sweep","removed":0}\n'
const LOGS_COMMAND = /^logs --no-color --since \S+ sync$/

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

afterEach(() => {
  vi.useRealTimers()
})

describe('stand recovery', () => {
  it('binds a purchase through the admin command in the sync service', async () => {
    const compose = vi.fn().mockResolvedValue('subscription bound, phase active')
    const stack = new OwnStack('test', compose)
    const account = '0000 1111 2222 3333 4444 5555 6666 7777'

    await stack.bindSubscription(account, 'sub_42')

    expect(compose).toHaveBeenCalledExactlyOnceWith([
      'exec', '-T', 'sync', '/numen-sync', 'admin', 'bind-subscription', '--account', account, '--subscription', 'sub_42',
    ])
  })

  it('ends a subscription through subscription_grants and updates its entitlement', async () => {
    const compose = vi.fn().mockResolvedValue('1\n')
    const stack = new OwnStack('test', compose)
    const account = '0000 1111 2222 3333 4444 5555 6666 7777'

    await stack.endSubscription(account, 3)

    expect(compose).toHaveBeenCalledOnce()
    const sql = compose.mock.calls[0]?.[1] as string
    expect(sql).toContain('WHERE provider_id IN (SELECT subscription_id FROM subscription_grants WHERE account_id = decode(\'00001111222233334444555566667777\', \'hex\'))')
    expect(sql).toContain('UPDATE entitlements SET period_end = now() - make_interval(days => 3)')
  })

  it('fails when ending a subscription updates no entitlement', async () => {
    const compose = vi.fn().mockResolvedValue('')
    const stack = new OwnStack('test', compose)
    const account = '0000 1111 2222 3333 4444 5555 6666 7777'

    await expect(stack.endSubscription(account, 3)).rejects.toThrow('the stand did not end the subscription of this account')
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
    expect(commands).toEqual([...interruption, 'ps --status running --quiet bucket', 'start bucket sync', 'exec -T sync /numen-sync healthcheck'])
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
    expect(commands).toEqual(['kill -s SIGSTOP bucket', ps, 'kill bucket', ps, ps, ps, 'start bucket sync', 'exec -T sync /numen-sync healthcheck'])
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
    expect(commands).toEqual(['kill -s SIGSTOP bucket', 'ps --status running --quiet bucket', 'kill bucket', 'ps --status running --quiet bucket'])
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
    expect(commands).toEqual([])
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

  it('cancels a pending interruption during teardown and restores the stand', async () => {
    const commands: string[] = []
    let probe: AbortSignal | undefined
    const stack = new OwnStack('test', async (args, _stdin, options) => {
      if (args.at(-1) === '/proc/net/dev') {
        probe = options?.signal
        return probe === undefined ? formatTraffic(10) : waitForAbort(probe)
      }
      commands.push(args.join(' '))
      return args[0] === 'logs' ? SWEEP_LINE : ''
    })

    await stack.bucketTransfer.recordFile('file', 100)
    stack.bucketTransfer.breakAfter('file', 'received', 20)
    await stack.resetServer()

    expect(probe?.aborted).toBe(true)
    expect(commands).toEqual(['down --volumes --remove-orphans', 'up --detach --wait --pull never', expect.stringMatching(LOGS_COMMAND)])
  })

  it('reads the new root key after recreating the stand', async () => {
    const commands: string[] = []
    const oldKey = '1'.repeat(64)
    const newKey = '2'.repeat(64)
    let key = oldKey
    const stack = new OwnStack('test', async (args) => {
      commands.push(args.join(' '))
      if (args[0] === 'up') key = newKey
      if (args[0] === 'logs') return SWEEP_LINE
      return args[0] === 'run' ? key + '\n' : ''
    })

    expect(await stack.readRootKey()).toBe(oldKey)
    await stack.resetServer()
    expect(await stack.readRootKey()).toBe(newKey)
    expect(commands).toEqual([
      'run --rm --no-deps --entrypoint cat keys /keys/root-public.hex',
      'down --volumes --remove-orphans',
      'up --detach --wait --pull never',
      expect.stringMatching(LOGS_COMMAND),
      'run --rm --no-deps --entrypoint cat keys /keys/root-public.hex',
    ])
  })

  it('waits after recreating the stand until the new server has run its first retention sweep', async () => {
    vi.useFakeTimers()
    let reads = 0
    const stack = new OwnStack('test', async (args) => {
      if (args[0] !== 'logs') return ''
      reads += 1
      return reads < 3 ? '{"msg":"server listening"}\n' : SWEEP_LINE
    })

    const reset = stack.resetServer()
    await vi.advanceTimersByTimeAsync(1_000)
    await reset

    expect(reads).toBe(3)
  })
})

describe('stand removal expiry', () => {
  const target = { vaultId: '1'.repeat(32), fileId: '2'.repeat(32) }

  it('waits for the exact removal, ages it and verifies its floor after pruning', async () => {
    const commands: string[] = []
    const answers = ['0', '1', '1', '0:1']
    const stack = new OwnStack('test', async (args, stdin) => {
      commands.push(stdin ?? args.join(' '))
      return stdin === undefined ? '' : (answers.shift() ?? '')
    })

    await stack.forgetRemovals([target])

    expect(commands).toHaveLength(5)
    expect(commands[0]).toContain('FROM files WHERE deleted AND')
    expect(commands[1]).toBe(commands[0])
    expect(commands[2]).toContain('UPDATE files SET committed_at')
    expect(commands[3]).toBe('exec -T sync /numen-sync admin prune-tombstones')
    expect(commands[4]).toContain('FROM file_floors WHERE')
    for (const index of [0, 1, 2, 4]) {
      expect(commands[index]).toContain(target.vaultId)
      expect(commands[index]).toContain(target.fileId)
    }
  })

  it.each(['1:1', '0:0'])('fails when the server reports removal state %s after pruning', async (state) => {
    const answers = ['1', '1', state]
    const stack = new OwnStack('test', async (_args, stdin) => (stdin === undefined ? '' : (answers.shift() ?? '')))

    await expect(stack.forgetRemovals([target])).rejects.toThrow('the server did not prune the scenario removal records')
  })

  it('leaves the server alone when the scenario has no removal', async () => {
    const compose = vi.fn<() => Promise<string>>().mockResolvedValue('')
    const stack = new OwnStack('test', compose)

    await stack.forgetRemovals([])

    expect(compose).not.toHaveBeenCalled()
  })
})
