/**
 * The native half of the application: the NumenCore plugin of Capacitor, which starts the core and keeps the recovery
 * words of the identity behind the screen lock of the phone. In a desktop browser under `npm run dev` the dev core
 * stands in for it; a release build carries no such code.
 */
import { registerPlugin } from '@capacitor/core'

export interface NumenCorePlugin {
  start(): Promise<{ port: number; dir: string; token: string; syncService: string }>
  saveRecoveryWords(request: { words: string[]; isSaved: boolean }): Promise<void>
  markRecoveryWordsSaved(): Promise<void>
  getRecoveryWordsState(): Promise<{ isKept: boolean; isSaved: boolean }>
  readRecoveryWords(): Promise<{ words: string[] }>
  shareText(request: { text: string }): Promise<void>
  copySensitiveText(request: { text: string }): Promise<void>
}

export const NumenCore = registerPlugin<NumenCorePlugin>('NumenCore', {
  web: import.meta.env.DEV
    ? () => import('./numenCoreDev').then((dev) => dev.createDevNumenCore())
    : undefined,
})
