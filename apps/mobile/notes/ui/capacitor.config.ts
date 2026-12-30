import type { CapacitorConfig } from '@capacitor/cli'

const config: CapacitorConfig = {
  appId: 'md.numen.notes',
  appName: 'Numen Notes',
  webDir: 'dist',
  android: { path: '../android' },
  // Capacitor logs every answer of a plugin, and the answer of `start` holds the token of the core.
  ios: { path: '../ios', loggingBehavior: 'none' },
  server: { androidScheme: 'http' },
  // Package.swift names iOS 18 only from this version of the Swift tools on.
  experimental: { ios: { spm: { swiftToolsVersion: '6.0' } } },
}

export default config
