/* global createElement, createStatusDot, state, writeDetail */
/* exported pickRun, createEnvironments */
const pickRun = (scenario) =>
  scenario.runs.find((run) => run.environment.id === state.environment) ??
  scenario.runs.find((run) => run.status === 'failed') ??
  scenario.runs[0]

const createEnvironmentOption = (run, current) =>
  createElement(
    'option',
    {
      value: run.environment.id,
      ...(run === current && { selected: '' }),
    },
    [run.status === 'failed' ? `${run.environment.label} (failed)` : run.environment.label],
  )

/* The runs of more systems and browsers than fit in a row are chosen from a list. */
const createEnvironments = (scenario, current) => {
  const list = createElement(
    'select',
    { 'aria-label': 'Environment' },
    scenario.runs.map((run) => createEnvironmentOption(run, current)),
  )
  list.addEventListener('change', () => {
    state.environment = list.value
    writeDetail(scenario)
    document.querySelector('.environments select')?.focus()
  })
  return createElement('div', { class: 'environments' }, [createStatusDot(current.status), list])
}
