export const FPS = 60
export const WIDTH = 1920
export const HEIGHT = 1080

export const COLORS = {
  paper: '#F4F1EA',
  ink: '#221E1B',
  inkSoft: '#5A524A',
  terracotta: '#A85424',
  marker: 'rgba(232, 150, 70, 0.38)',
  dot: 'rgba(43, 38, 34, 0.08)',
} as const

export const FONTS = {
  sans: '"Inter Variable", -apple-system, sans-serif',
  mono: 'ui-monospace, SFMono-Regular, Menlo, monospace',
} as const

/** The length of each scene in seconds, 44 in all. */
export const SECONDS = {
  away: 6,
  everywhere: 6,
  ask: 12,
  arrives: 4,
  answers: 6,
  encrypted: 5,
  end: 5,
} as const
