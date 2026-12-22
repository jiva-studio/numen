import type React from 'react'
import { Accent, Caption } from '../components/Caption'
import { Screen } from '../components/Screen'
import { Stage } from '../components/Stage'

/** The agent on the computer answers a question from the notes. */
export const Scene5Answers: React.FC = () => (
  <Stage direction="column" gap={44}>
    <Caption>
      Ask, and it answers <Accent>from your notes.</Accent>
    </Caption>
    <Screen name="mac-agent" device="window" width={1390} />
  </Stage>
)
