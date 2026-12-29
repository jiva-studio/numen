/** The stand-ins of the agent programs a scenario installs on its computer. */
import fs from 'node:fs'
import path from 'node:path'
import * as platform from './platform.js'

interface StandInProgram {
  readonly place: string
  readonly variable: string
  readonly script: string
}

/** The seconds a stand-in program takes to list its models, about as long as the real programs take. */
const LISTING_SECONDS = 1

function createClaudeScript(models: readonly string[]): string {
  const answer = JSON.stringify({
    type: 'control_response',
    response: {
      subtype: 'success',
      request_id: 'numen-models',
      response: { models: models.map((name) => ({ value: name.toLowerCase(), displayName: name })) },
    },
  })
  return `#!/bin/sh\nread -r request\nsleep ${LISTING_SECONDS}\nprintf '%s\\n' '${answer}'\n`
}

/** A program that is asked and gives no answer within a scenario. */
const SILENT_SCRIPT = '#!/bin/sh\nexec sleep 120\n'

/**
 * Each agent program a scenario installs: the place in the home folder it is put at, and the variable that names it to
 * its plugin, so that a program of the machine the run is on is never started, and the script of the stand-in.
 */
const INSTALLED_PROGRAMS: Readonly<Record<string, StandInProgram | undefined>> = {
  'Claude Code': { place: '.local/bin/claude', variable: 'NUMEN_CLAUDE_COMMAND', script: createClaudeScript(['Opus', 'Haiku']) },
}

function getProgram(name: string): StandInProgram {
  const program = INSTALLED_PROGRAMS[name]
  if (program === undefined) {
    throw new Error(`no stand-in of the program "${name}": use ${Object.keys(INSTALLED_PROGRAMS).join(', ')}`)
  }
  return program
}

const getTarget = (state: string, program: StandInProgram): string => path.join(state, 'home', program.place)

/** A live scenario runs the program of the machine, which has to be there. */
export function assertProgramInstalled(name: string): void {
  const command = path.basename(getProgram(name).place)
  if (!platform.isCommandOnPath(command)) {
    throw new Error(`the program "${name}" is not installed on this computer: "${command}" is not on the PATH`)
  }
}

/** Puts the stand-in in the home folder of the state and returns the variable that names it to its plugin. */
export function installStandInProgram(state: string, name: string): Record<string, string> {
  const program = getProgram(name)
  const target = getTarget(state, program)
  fs.mkdirSync(path.dirname(target), { recursive: true })
  fs.writeFileSync(target, program.script, { mode: 0o755 })
  return { [program.variable]: target }
}

/** Replaces the installed stand-in with a program that gives no answer. */
export function silenceStandInProgram(state: string, name: string): void {
  const target = getTarget(state, getProgram(name))
  if (!fs.existsSync(target)) {
    throw new Error(`the program "${name}" has no stand-in: begin with the program "${name}" is installed on this computer`)
  }
  fs.writeFileSync(target, SILENT_SCRIPT, { mode: 0o755 })
}
