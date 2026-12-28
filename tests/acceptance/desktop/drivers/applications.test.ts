import { describe, expect, it } from 'vitest'
import { Applications, type LoggedApplication } from './applications.js'

const withLog = (log: string | undefined): LoggedApplication => ({ readServerLog: () => log })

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

  it('keeps no log of an application whose server did not start', () => {
    const applications = new Applications()
    applications.add('reader', withLog(undefined))
    expect(applications.readLogs()).toStrictEqual([])
  })
})
