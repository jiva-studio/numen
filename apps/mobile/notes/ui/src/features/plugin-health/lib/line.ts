/** One health item of a plugin as a line of the vault menu: what the plugin says does not work, and how badly. */
export interface HealthLine {
  readonly id: string
  readonly text: string
  readonly severity: 'warning' | 'error'
}

/** The health lines told as one: the worst line as the title, the other texts after it, each text once. */
export interface HealthSummary {
  readonly title: string
  readonly detail: string
  readonly severity: 'warning' | 'error'
}

/** The lines told as one, errors first; nothing for no lines. */
export function getHealthSummary(lines: readonly HealthLine[]): HealthSummary | null {
  const ordered = [...lines].sort(
    (first, second) => Number(second.severity === 'error') - Number(first.severity === 'error'),
  )
  const texts = [...new Set(ordered.map((line) => line.text))]
  if (texts.length === 0) return null
  const [title = '', ...rest] = texts
  return {
    title,
    detail: rest.join(' · '),
    severity: ordered.some((line) => line.severity === 'error') ? 'error' : 'warning',
  }
}
