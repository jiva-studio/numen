import { describe, expect, it } from 'vitest'
import { Applications, type LoggedApplication } from './applications.js'

const withLog = (log: string | undefined): LoggedApplication => ({
  readServerLog: () => log,
  readFailureState: () => Promise.resolve(log === undefined ? [] : [{ name: 'goroutines', log }]),
})

describe('Applications', () => {
  it('keeps the log of each application under a file name of its own, in the order they started', () => {
    const applications = new Applications()
    applications.add('server', withLog('first'))
    applications.add('second computer', withLog('second'))
    applications.add('second reader', withLog('third'))
    expect(applications.readLogs()).toStrictEqual([
      { name: 'server.log', log: 'first' },
      { name: 'second-computer.log', log: 'second' },
      { name: 'second-reader.log', log: 'third' },
    ])
  })

  it('names the state of each application after the application', async () => {
    const applications = new Applications()
    applications.add('server', withLog('first'))
    applications.add('second computer', withLog('second'))
    applications.add('reader', withLog(undefined))
    expect(await applications.readFailureStates()).toStrictEqual([
      { name: 'server-goroutines.txt', log: 'first' },
      { name: 'second-computer-goroutines.txt', log: 'second' },
    ])
  })

  it('keeps no log of an application whose server did not start', () => {
    const applications = new Applications()
    applications.add('reader', withLog(undefined))
    expect(applications.readLogs()).toStrictEqual([])
  })
})
