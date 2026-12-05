import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import { SignOutDialog } from './sign-out-dialog'

const mocks = vi.hoisted(() => ({
  navigate: vi.fn(),
  logout: vi.fn(() => Promise.resolve()),
}))

const MOCK_HREF = 'https://app.test/dashboard?tab=1'

vi.mock('@/api/client', () => ({ logout: mocks.logout }))

vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>()
  return {
    ...actual,
    useNavigate: () => mocks.navigate,
    useLocation: () => ({ href: MOCK_HREF }),
  }
})

function renderDialog(queryClient = new QueryClient()) {
  return render(
    <QueryClientProvider client={queryClient}>
      <SignOutDialog open onOpenChange={vi.fn()} />
    </QueryClientProvider>
  )
}

describe('SignOutDialog', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('logs out, clears cached data and navigates to sign-in with the current location as redirect', async () => {
    const queryClient = new QueryClient()
    queryClient.setQueryData(['data'], { secret: true })
    const { getByRole } = await renderDialog(queryClient)

    await userEvent.click(getByRole('button', { name: /^Sign out$/i }))

    await vi.waitFor(() =>
      expect(mocks.navigate).toHaveBeenCalledWith({
        to: '/sign-in',
        search: { redirect: MOCK_HREF },
        replace: true,
      })
    )
    expect(mocks.logout).toHaveBeenCalledOnce()
    expect(queryClient.getQueryData(['data'])).toBeUndefined()
  })

  it('still signs out locally when the logout request fails', async () => {
    mocks.logout.mockRejectedValueOnce(new Error('offline'))
    const { getByRole } = await renderDialog()

    await userEvent.click(getByRole('button', { name: /^Sign out$/i }))

    await vi.waitFor(() => expect(mocks.navigate).toHaveBeenCalledOnce())
  })

  it('does not log out or navigate when Cancel is clicked', async () => {
    const { getByRole } = await renderDialog()

    await userEvent.click(getByRole('button', { name: /^Cancel$/i }))

    expect(mocks.logout).not.toHaveBeenCalled()
    expect(mocks.navigate).not.toHaveBeenCalled()
  })
})
