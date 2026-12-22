export const FPS = 60
export const WIDTH = 1920
export const HEIGHT = 1080

export const COLORS = {
  paper: '#F4F1EA',
  paperCard: '#FAF8F3',
  paperElevated: '#FFFFFF',
  paperBorder: '#E5DFD3',
  ink: '#221E1B',
  inkSoft: '#49423B',
  inkMuted: '#8B8177',
  terracotta: '#A85424',
  terracottaSoft: 'rgba(168, 84, 36, 0.12)',
  terracottaGlow: 'rgba(168, 84, 36, 0.24)',
  syncedGreen: '#2E7D4F',
  syncedBg: 'rgba(46, 125, 79, 0.12)',
  desk: '#C2CEBF',
  deskShade: '#A5B5A4',
  cardHeader: '#DFE8DB',
  darkSquircle: '#191715',
} as const

export const FONTS = {
  sans: '"Inter", -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif',
  serif: 'Georgia, "Times New Roman", serif',
  mono: '"JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, monospace',
} as const

/** Where each scene starts and how long it runs, in frames, set to the narration. */
export const TIMING = {
  s1Start: 0,
  s1Dur: 720,
  s2Start: 720,
  s2Dur: 780,
  s3Start: 1500,
  s3Dur: 630,
  s4Start: 2130,
  s4Dur: 660,
  s5Start: 2790,
  s5Dur: 750,
  s6Start: 3540,
  s6Dur: 390,
  totalFrames: 3930,
} as const
