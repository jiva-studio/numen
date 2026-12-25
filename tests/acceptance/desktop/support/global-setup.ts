/**
 * Runs once before the scenarios: a run that must have the real sync server stops here, in plain words, when the
 * environment names none, and a run that starts servers of its own compiles PDFium for them.
 */
import { keepCompilation, openPdf } from '../drivers/pdfium.js'
import { Server } from '../drivers/server.js'
import { isStackRequired, NO_STACK_MESSAGE, readStack } from '../drivers/sync-stack.js'
import { World } from '../drivers/world.js'

const VAULT = 'Test'
const FILE = 'page.pdf'

const compilePdfium = async (): Promise<() => void> => {
  const world = World.create()
  try {
    world.addVault(VAULT)
    world.copySample(VAULT, 'PDF', FILE, 'pages.pdf')
    const server = await Server.start({
      application: 'editor',
      vault: world.getFolder(VAULT),
      readPageText: () => undefined,
      environment: [],
      programs: [],
      isLive: false,
      pluginSettings: {},
      hasPlaintextKeyFile: false,
    })
    try {
      await openPdf(server.getBaseURL(), FILE)
      return keepCompilation(server.state)
    } finally {
      await server.stop()
    }
  } finally {
    world.remove()
  }
}

export default async function setUp(): Promise<(() => void) | undefined> {
  if (readStack() === undefined && isStackRequired()) throw new Error(NO_STACK_MESSAGE)
  // A live scenario measures the installation a person has, so it compiles PDFium itself.
  return process.env.NUMEN_ACCEPTANCE_LIVE === '1' ? undefined : compilePdfium()
}
