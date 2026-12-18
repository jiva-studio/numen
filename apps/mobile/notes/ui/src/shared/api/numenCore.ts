/**
 * The native half of the application: the NumenCore plugin of Capacitor, which starts the core and keeps the recovery
 * words of the identity behind the screen lock of the phone. In a desktop browser under `npm run dev` the dev core
 * replaces it; a release build has no such code.
 */
import { registerPlugin, type PluginListenerHandle } from '@capacitor/core'

export interface NumenCorePlugin {
  start(): Promise<{ port: number; dir: string; token: string; syncService: string }>
  saveRecoveryWords(request: { words: string[]; isSaved: boolean }): Promise<void>
  markRecoveryWordsSaved(): Promise<void>
  getRecoveryWordsState(): Promise<{ isKept: boolean; isSaved: boolean }>
  readRecoveryWords(): Promise<{ words: string[] }>
  shareText(request: { text: string }): Promise<void>
  copySensitiveText(request: { text: string }): Promise<void>
  openAudio(): Promise<{ sourceId: string }>
  closeAudio(request: { sourceId: string; shouldDiscard: boolean }): Promise<void>
  addListener(
    event: 'microphoneError',
    listener: (error: { sourceId: string; message: string }) => void,
  ): Promise<PluginListenerHandle>
}

export const NumenCore = registerPlugin<NumenCorePlugin>('NumenCore', {
  web: import.meta.env.DEV
    ? () => import('./numenCoreDev').then((dev) => dev.createDevNumenCore())
    : undefined,
})
