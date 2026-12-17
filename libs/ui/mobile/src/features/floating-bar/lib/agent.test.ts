import { describe, expect, it } from 'vitest'
import { getAgentIcon, getAgentTap, getAgentTone, hasWords } from './agent'

const AT_REST = { isOpen: false, isRecording: false, hasText: false }
const OPEN = { isOpen: true, isRecording: false, hasText: false }
const WRITTEN = { isOpen: true, isRecording: false, hasText: true }
const RECORDING = { isOpen: true, isRecording: true, hasText: true }

describe('the agent button', () => {
  it('shows the chat mark on glass at rest, and a tap opens the field', () => {
    expect([getAgentIcon(AT_REST), getAgentTone(AT_REST), getAgentTap(AT_REST)]).toEqual([
      'chat',
      'glass',
      'open',
    ])
  })

  it('shows a microphone on the accent in an empty field, and a tap does nothing', () => {
    expect([getAgentIcon(OPEN), getAgentTone(OPEN), getAgentTap(OPEN)]).toEqual([
      'microphone',
      'accent',
      'none',
    ])
  })

  it('shows an arrow on the accent over words, and a tap sends them', () => {
    expect([getAgentIcon(WRITTEN), getAgentTone(WRITTEN), getAgentTap(WRITTEN)]).toEqual([
      'send',
      'accent',
      'send',
    ])
  })

  it('shows a microphone on the alarm while recording, whatever the field holds', () => {
    expect([getAgentIcon(RECORDING), getAgentTone(RECORDING)]).toEqual(['microphone', 'alarm'])
  })
})

it('counts blanks as no words', () => {
  expect(hasWords('  \n ')).toBe(false)
  expect(hasWords(' peas ')).toBe(true)
})
