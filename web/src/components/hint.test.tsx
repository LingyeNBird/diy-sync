import { describe, expect, it } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import { Hint } from './hint'

describe('Hint', () => {
  it('shows a tooltip on hover and can name an icon button', async () => {
    const { getByRole } = await render(
      <Hint text='Delete' label>
        <button type='button'>×</button>
      </Hint>
    )
    const button = getByRole('button', { name: 'Delete' })
    await userEvent.hover(button)
    await expect.element(getByRole('tooltip')).toHaveTextContent('Delete')
  })

  it('adds nothing without text', async () => {
    const { getByRole, container } = await render(
      <Hint text={undefined}>
        <button type='button'>x</button>
      </Hint>
    )
    await userEvent.hover(getByRole('button'))
    expect(container.ownerDocument.querySelector('[role=tooltip]')).toBeNull()
  })
})
