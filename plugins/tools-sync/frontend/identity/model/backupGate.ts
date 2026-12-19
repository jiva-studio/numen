/**
 * The backup Numen Sync asks for before it starts, a plan is bought or a license key is linked: the host creates the
 * identity where there is none, and while its backup is not made a dialog offers the two ways of it on the page
 * "Identity and licenses". The action goes on by itself once the backup is made, and "Cancel" leaves everything as it was.
 * While it waits it only reads the identity: an identity deleted meanwhile is not created again.
 */

/** How long the gate waits for the backup the person started on the page of the identity. */
const BACKUP_WAIT_MS = 30 * 60_000

/** How often the gate reads whether the backup is made while it waits. */
const BACKUP_POLL_MS = 2_000

/** The way of the backup the person chose: the recovery kit or the check of the words. */
type BackupWay = 'kit' | 'words'

/** The dialog of the gate: the failure to read the identity, empty while it asks for the backup. */
interface BackupGateView {
  readonly problem: string
  readonly onKit: () => void
  readonly onWords: () => void
  readonly onIdentity: () => void
  readonly onCancel: () => void
}

export interface BackupGateDeps {
  readonly getOrCreate: () => Promise<boolean>
  readonly isBackedUp: () => Promise<boolean>
  readonly openBackup: (way: BackupWay) => void
  readonly openIdentity: () => void
  readonly openDialog: (view: BackupGateView) => () => void
  readonly describe: (failure: unknown) => string
  readonly wait: (ms: number) => Promise<void>
}

/**
 * Runs the action at once when the backup is made, and otherwise once the person made it. The promise settles when
 * the action ran, or when the person closed the dialog or went to the page of the identity without a backup.
 */
export const createBackupGate =
  (deps: BackupGateDeps) =>
  async (action: () => Promise<unknown>): Promise<void> => {
    let problem = ''
    try {
      if (await deps.getOrCreate()) {
        await action()
        return
      }
    } catch (failure) {
      problem = deps.describe(failure)
    }
    await askForBackup(deps, problem, action)
  }

const askForBackup = (
  deps: BackupGateDeps,
  problem: string,
  action: () => Promise<unknown>,
): Promise<void> =>
  new Promise<void>((resolve, reject) => {
    const close = deps.openDialog({
      problem,
      onKit: () => startBackup('kit'),
      onWords: () => startBackup('words'),
      onIdentity: () => {
        close()
        deps.openIdentity()
        resolve()
      },
      onCancel: () => {
        close()
        resolve()
      },
    })
    function startBackup(way: BackupWay): void {
      close()
      deps.openBackup(way)
      waitForBackup(deps, action).then(resolve, reject)
    }
  })

const waitForBackup = async (
  deps: BackupGateDeps,
  action: () => Promise<unknown>,
): Promise<void> => {
  for (let waited = 0; waited < BACKUP_WAIT_MS; waited += BACKUP_POLL_MS) {
    await deps.wait(BACKUP_POLL_MS)
    if (await deps.isBackedUp().catch(() => false)) {
      await action()
      return
    }
  }
}
