/**
 * Reaching the core the application carries and binding the generated RPC clients once over its
 * transport.
 */
import { registerPlugin } from '@capacitor/core'
import {
  createBearerTransport,
  createFileRpc,
  createNoteRpc,
  createVaultRpc,
  type Transport,
} from '@numen/core-client'

interface CorePlugin {
  start(): Promise<{ port: number; dir: string; token: string }>
}

const NumenCore = registerPlugin<CorePlugin>('NumenCore')

/** The generated RPC clients bound once to the core transport. */
export function createMobileClients(transport: Transport) {
  return {
    vault: createVaultRpc(transport),
    notes: createNoteRpc(transport),
    files: createFileRpc(transport),
  }
}

export type MobileClients = ReturnType<typeof createMobileClients>

/** Starts the core through the native plugin and returns the loopback transport for its port. */
export async function startCore(): Promise<{
  readonly port: number
  readonly dir: string
  readonly transport: Transport
}> {
  const { port, dir, token } = await NumenCore.start()
  const transport = createBearerTransport(`http://127.0.0.1:${port}`, token)
  return { port, dir, transport }
}
