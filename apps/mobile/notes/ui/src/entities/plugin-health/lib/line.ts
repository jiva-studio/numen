/** One health item of a plugin, named `<plugin id>/<key>`: what the plugin says does not work, and how badly. */
export interface HealthLine {
  readonly id: string
  readonly text: string
  readonly severity: 'warning' | 'error'
}
