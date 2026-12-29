/** The applications a scenario started, each under its name, for the logs a failed scenario keeps. */

export interface LoggedApplication {
  /** Returns nothing for an application whose server did not start. */
  readServerLog(): string | undefined
  /** Ends the plugin processes of the application. */
  readFailureState(): Promise<readonly ApplicationLog[]>
}

export interface ApplicationLog {
  readonly name: string
  readonly log: string
}

const getFileName = (name: string): string => name.replaceAll(' ', '-')

export class Applications {
  private readonly started: { readonly name: string; readonly application: LoggedApplication }[] = []

  /** Adds an application before it starts, so the log of one that fails on its way is kept too. */
  add(name: string, application: LoggedApplication): void {
    this.started.push({ name, application })
  }

  readLogs(): ApplicationLog[] {
    return this.started.flatMap(({ name, application }) => {
      const log = application.readServerLog()
      return log === undefined ? [] : [{ name: `${getFileName(name)}.log`, log }]
    })
  }

  async readFailureStates(): Promise<ApplicationLog[]> {
    const states: ApplicationLog[] = []
    for (const { name, application } of this.started) {
      for (const part of await application.readFailureState()) states.push({ name: `${getFileName(name)}-${part.name}.txt`, log: part.log })
    }
    return states
  }
}
