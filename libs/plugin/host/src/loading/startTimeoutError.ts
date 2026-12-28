/** The failure of a plugin that has not started within its limit of `seconds`. */
export class PluginStartTimeoutError extends Error {
  constructor(readonly seconds: number) {
    super(`The plugin did not start within ${seconds} s`)
    this.name = 'PluginStartTimeoutError'
  }
}
