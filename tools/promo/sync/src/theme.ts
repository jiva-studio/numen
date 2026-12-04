export const FPS = 60
export const WIDTH = 1920
export const HEIGHT = 1080

export const COLORS = {
  paper: '#F4F1EA',
  paperCard: '#FAF8F3',
  paperElevated: '#FFFFFF',
  paperBorder: '#E5DFD3',
  ink: '#221E1B',
  inkSoft: '#5A524A',
  inkMuted: '#8B8177',
  terracotta: '#A85424',
  terracottaSoft: 'rgba(168, 84, 36, 0.12)',
  terracottaGlow: 'rgba(168, 84, 36, 0.24)',
  syncedGreen: '#2E7D4F',
  syncedBg: 'rgba(46, 125, 79, 0.12)',
  darkSquircle: '#191715',
  dot: 'rgba(43, 38, 34, 0.08)',
} as const

export const FONTS = {
  sans: '"Inter", -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif',
  serif: 'Georgia, "Times New Roman", serif',
  mono: '"JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, monospace',
} as const

/** Scene frame boundaries at 60fps (53.5s total = 3210 frames, synced to Halit VO). */
export const TIMING = {
  s1Start: 0,
  s1Dur: 630,     // 0.0s – 10.5s  (Hook: library trapped -> Meet Numen Sync)
  s2Start: 630,
  s2Dur: 780,     // 10.5s – 23.5s (Every Device: Mac -> Mac + PC + Phone)
  s3Start: 1410,
  s3Dur: 630,     // 23.5s – 34.0s (Private: encrypted, not even we can read a word)
  s4Start: 2040,
  s4Dur: 780,     // 34.0s – 47.0s (Zero Data: 12 words, no email/password/profile)
  s5Start: 2820,
  s5Dur: 390,     // 47.0s – 53.5s (Outro: n + Numen Sync + numen.md/sync)
  totalFrames: 3210,
} as const
