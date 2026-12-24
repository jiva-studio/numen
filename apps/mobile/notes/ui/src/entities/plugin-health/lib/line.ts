/**
 * One health item of a plugin, named `<plugin id>/<key>`: what the plugin says does not work, and how badly. `key`
 * names the concern, such as `sync-failed`.
 */
export interface HealthLine {
  readonly id: string
  readonly key: string
  readonly text: string
  readonly severity: 'warning' | 'error'
}
