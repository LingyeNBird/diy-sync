import { useState } from 'react'
import { describe, expect, it } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import { NumberInput } from './number-input'

function Field(props: {
  start: number
  min?: number
  max?: number
  step?: number
}) {
  const [v, setV] = useState(props.start)
  return (
    <NumberInput
      id='n'
      value={v}
      min={props.min}
      max={props.max}
      step={props.step}
      onChange={setV}
    />
  )
}

describe('NumberInput', () => {
  it('steps by its step without float noise', async () => {
    const { getByRole } = await render(
      <Field start={1.5} min={1} max={2.5} step={0.05} />
    )
    await userEvent.click(getByRole('button', { name: 'Increase' }))
    await expect.element(getByRole('spinbutton')).toHaveValue(1.55)
    await userEvent.click(getByRole('button', { name: 'Decrease' }))
    await userEvent.click(getByRole('button', { name: 'Decrease' }))
    await expect.element(getByRole('spinbutton')).toHaveValue(1.45)
  })

  it('stops at min and max', async () => {
    const { getByRole } = await render(<Field start={31} min={10} max={32} />)
    const up = getByRole('button', { name: 'Increase' })
    await userEvent.click(up)
    await expect.element(getByRole('spinbutton')).toHaveValue(32)
    await expect.element(up).toBeDisabled()
  })
})
