import { describe, expect, it, vi } from 'vitest'
import { createBackupGate, type BackupGateDeps } from './backupGate'

type BackupGateView = Parameters<BackupGateDeps['openDialog']>[0]

const KEYCHAIN = "Could not read this device's identity. Check the system keychain."

function createDeps(answers: readonly (boolean | Error)[]) {
  const queue = [...answers]
  const views: BackupGateView[] = []
  const closed = vi.fn()
  const answer = (): Promise<boolean> => {
    const next = queue.length > 1 ? queue.shift() : queue[0]
    return next instanceof Error ? Promise.reject(next) : Promise.resolve(next ?? false)
  }
  const deps: BackupGateDeps = {
    getOrCreate: vi.fn(answer),
    isBackedUp: vi.fn(answer),
    openBackup: vi.fn(),
    openIdentity: vi.fn(),
    openDialog: vi.fn((view: BackupGateView) => {
      views.push(view)
      return closed
    }),
    describe: (failure) => (failure instanceof Error ? failure.message : String(failure)),
    wait: () => Promise.resolve(),
  }
  return { deps, views, closed }
}

describe('the backup before Numen Sync starts', () => {
  it('runs the action at once when the backup is made', async () => {
    const { deps } = createDeps([true])
    const action = vi.fn(() => Promise.resolve())

    await createBackupGate(deps)(action)

    expect(action).toHaveBeenCalledOnce()
    expect(deps.openDialog).not.toHaveBeenCalled()
  })

  it('asks for the backup and goes on once the words are checked, reading the identity without creating it', async () => {
    const { deps, views, closed } = createDeps([false, false, true])
    const action = vi.fn(() => Promise.resolve())

    const running = createBackupGate(deps)(action)
    await vi.waitFor(() => expect(views).toHaveLength(1))
    expect(views[0]?.problem).toBe('')
    expect(action).not.toHaveBeenCalled()
    views[0]?.onWords()
    await running

    expect(deps.openBackup).toHaveBeenCalledExactlyOnceWith('words')
    expect(deps.getOrCreate).toHaveBeenCalledOnce()
    expect(deps.isBackedUp).toHaveBeenCalledTimes(2)
    expect(closed).toHaveBeenCalled()
    expect(action).toHaveBeenCalledOnce()
  })

  it('opens the recovery kit as the other way of the backup', async () => {
    const { deps, views } = createDeps([false, true])

    const running = createBackupGate(deps)(() => Promise.resolve())
    await vi.waitFor(() => expect(views).toHaveLength(1))
    views[0]?.onKit()
    await running

    expect(deps.openBackup).toHaveBeenCalledExactlyOnceWith('kit')
  })

  it('leaves everything as it was on Cancel', async () => {
    const { deps, views, closed } = createDeps([false])
    const action = vi.fn(() => Promise.resolve())

    const running = createBackupGate(deps)(action)
    await vi.waitFor(() => expect(views).toHaveLength(1))
    views[0]?.onCancel()
    await running

    expect(closed).toHaveBeenCalledOnce()
    expect(action).not.toHaveBeenCalled()
    expect(deps.openBackup).not.toHaveBeenCalled()
  })

  it('shows a key store that refuses and opens Identity and licenses', async () => {
    const { deps, views } = createDeps([new Error(KEYCHAIN)])
    const action = vi.fn(() => Promise.resolve())

    const running = createBackupGate(deps)(action)
    await vi.waitFor(() => expect(views).toHaveLength(1))
    expect(views[0]?.problem).toBe(KEYCHAIN)
    views[0]?.onIdentity()
    await running

    expect(deps.openIdentity).toHaveBeenCalledOnce()
    expect(action).not.toHaveBeenCalled()
  })
})
