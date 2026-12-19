import { getRecoverErrorText, recoverKey } from './syncBilling'

interface KeyRecoveryPage {
  form: HTMLFormElement
  input: HTMLInputElement
  submit: HTMLButtonElement
  error: HTMLElement
  result: HTMLElement
  key: HTMLElement
  copy: HTMLButtonElement
}

function findPage(): KeyRecoveryPage | undefined {
  const form = document.querySelector<HTMLFormElement>('[data-key-form]')
  const result = document.querySelector<HTMLElement>('[data-key-result]')
  const page = {
    form,
    input: form?.querySelector<HTMLInputElement>('input[name="transaction"]'),
    submit: form?.querySelector<HTMLButtonElement>('button[type="submit"]'),
    error: document.querySelector<HTMLElement>('[data-key-error]'),
    result,
    key: result?.querySelector<HTMLElement>('[data-key]'),
    copy: result?.querySelector<HTMLButtonElement>('[data-key-copy]'),
  }
  return Object.values(page).every(Boolean) ? (page as KeyRecoveryPage) : undefined
}

/**
 * Sends the transaction ID of the lost key page to the account server and shows the new key once. The form goes away
 * after a key is shown, because a second request would revoke that key too.
 */
export function initKeyRecovery(serverUrl: string): void {
  const page = findPage()
  if (!page) return
  const { form, input, submit, error, result, key, copy } = page

  const showError = (text: string): void => {
    error.textContent = text
    error.hidden = false
  }

  const recover = async (): Promise<void> => {
    const transactionId = input.value.trim()
    error.hidden = true
    if (!transactionId.startsWith('txn_'))
      return showError(getRecoverErrorText({ error: 'bad_request' }))
    submit.disabled = true
    const answer = await recoverKey(serverUrl, transactionId)
    submit.disabled = false
    if (!answer.ok) return showError(getRecoverErrorText(answer))
    key.textContent = answer.value
    form.hidden = true
    result.hidden = false
  }

  form.addEventListener('submit', (event) => {
    event.preventDefault()
    recover().catch(() => showError(getRecoverErrorText({ error: 'unexpected' })))
  })

  copy.addEventListener('click', () => {
    navigator.clipboard.writeText(key.textContent).then(
      () => copy.replaceChildren('Copied'),
      () => copy.replaceChildren('Select the key and copy it'),
    )
  })
}
