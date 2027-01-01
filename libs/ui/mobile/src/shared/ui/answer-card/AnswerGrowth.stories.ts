import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { onMounted, onUnmounted, ref } from 'vue'
import AnswerCard from './AnswerCard.vue'

const meta: Meta = {
  title: 'Components/Phone/Messages/Answer growth',
  tags: ['behavior'],
}

export default meta

const reply = [
  'Встреча назначена на четверг.',
  'В заметке «План запуска» осталось три незакрытых пункта.',
  '- Согласовать список участников и отправить приглашения.',
  '- Проверить, что тестовая сборка доступна всей команде.',
  '- Собрать замечания к макетам и передать их дизайнеру.',
  'На встрече обсудите сроки и назначьте ответственных за каждый пункт.',
  'В прошлый раз команда договорилась провести ещё одну проверку перед публикацией.',
].join('\n\n')

export const Growing: StoryObj = {
  render: () => ({
    components: { AnswerCard },
    setup() {
      const text = ref('')
      const isRunning = ref(true)
      const isShown = ref(true)
      let timer: number
      function onRestart() {
        window.clearInterval(timer)
        isShown.value = true
        isRunning.value = true
        text.value = ''
        let tick = 0
        timer = window.setInterval(() => {
          tick += 1
          if (tick < 12) return
          text.value = reply.slice(0, text.value.length + 6)
          if (text.value === reply) {
            isRunning.value = false
            window.clearInterval(timer)
          }
        }, 180)
      }
      onMounted(onRestart)
      onUnmounted(() => window.clearInterval(timer))
      return { text, isRunning, isShown, onRestart }
    },
    template: `
      <div style="position: relative; block-size: 100dvh; background: var(--numen-surface)">
        <button style="position: absolute; inset: 0; inline-size: 100%; color: var(--numen-hushed)"
          aria-label="Повторить ответ" @click="onRestart" />
        <div style="position: absolute; inset-inline: 0.75rem; inset-block-end: var(--numen-float-above)">
          <AnswerCard v-if="isShown" title="Numen" :text="text" step="Читаю заметку «План запуска»"
            :is-running="isRunning" @dismiss="isShown = false" />
        </div>
      </div>
    `,
  }),
}
