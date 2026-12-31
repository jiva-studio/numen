import { describe, expect, it } from 'vitest'
import {
  getAgentIcon,
  getAgentLabel,
  getAgentTap,
  getAgentTone,
  hasWords,
  isTapLocked,
} from './agent'

const describeButton = (state: Parameters<typeof getAgentIcon>[0]) => ({
  icon: getAgentIcon(state),
  tone: getAgentTone(state),
  tap: getAgentTap(state),
  label: getAgentLabel(state),
})

describe('the agent button', () => {
  it('always allows a recording to stop, even when the other actions are locked', () => {
    expect(isTapLocked('all', 'stop')).toBe(false)
    expect(isTapLocked('all', 'open')).toBe(true)
    expect(isTapLocked('all', 'start')).toBe(true)
    expect(isTapLocked('all', 'send')).toBe(true)
  })

  it('opens the field at rest, also over a draft', () => {
    const expected = { icon: 'chat', tone: 'glass', tap: 'open', label: 'openLabel' }
    expect(describeButton({ isOpen: false, isRecording: false, hasText: false })).toEqual(expected)
    expect(describeButton({ isOpen: false, isRecording: false, hasText: true })).toEqual(expected)
  })

  it('starts a dictation in an empty field', () => {
    expect(describeButton({ isOpen: true, isRecording: false, hasText: false })).toEqual({
      icon: 'microphone',
      tone: 'accent',
      tap: 'start',
      label: 'talkLabel',
    })
  })

  it('sends the words of an open field', () => {
    expect(describeButton({ isOpen: true, isRecording: false, hasText: true })).toEqual({
      icon: 'send',
      tone: 'accent',
      tap: 'send',
      label: 'sendLabel',
    })
  })

  it.each([true, false])('stops a running dictation, with words heard: %s', (hasText) => {
    expect(describeButton({ isOpen: true, isRecording: true, hasText })).toEqual({
      icon: 'stop',
      tone: 'alarm',
      tap: 'stop',
      label: 'stopLabel',
    })
  })
})

it('counts blanks as no words', () => {
  expect(hasWords('  \n ')).toBe(false)
  expect(hasWords(' peas ')).toBe(true)
})
