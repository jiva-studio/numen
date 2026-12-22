import type React from 'react'
import { Accent, Caption } from '../components/Caption'
import { Screen } from '../components/Screen'
import { Stage } from '../components/Stage'

const STEPS = [
  { name: 'phone-speaking', words: 'Hold and speak' },
  { name: 'phone-send', words: 'Press Send' },
  { name: 'phone-answer', words: 'The note is changed' },
] as const

/** One request on the phone: heard into the message, sent, and done by the agent. */
export const Scene3Ask: React.FC = () => (
  <Stage gap={56}>
    <div style={{ width: 400 }}>
      <Caption align="left" size={76}>
        Say it.
        <br />
        <Accent>
          The agent
          <br />
          does it.
        </Accent>
      </Caption>
    </div>
    {STEPS.map(({ name, words }, index) => (
      <div
        key={name}
        style={{ display: 'flex', flexDirection: 'column', alignItems: 'center', gap: 28 }}
      >
        <Caption size={34} delay={index * 170}>
          {words}
        </Caption>
        <Screen name={name} device="phone" width={414} delay={index * 170} />
      </div>
    ))}
  </Stage>
)
