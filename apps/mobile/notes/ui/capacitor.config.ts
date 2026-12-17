import type { CapacitorConfig } from '@capacitor/cli'

const config: CapacitorConfig = {
  appId: 'md.numen.notes',
  appName: 'Numen Notes',
  webDir: 'dist',
  android: { path: '../android' },
  server: { androidScheme: 'http' },
}

export default config
