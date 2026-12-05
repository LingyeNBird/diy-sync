import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import type { Binding, Connection, SyncFolder } from '@/lib/types'
import { Button } from '@/components/ui/button'
import { NewBindingDialog } from './new-binding-dialog'

const mocks = vi.hoisted(() => ({
  api: vi.fn(),
  data: {
    folders: [] as SyncFolder[],
    bindings: [] as Binding[],
    refresh: vi.fn(),
  },
}))

vi.mock('@/api/client', () => ({ api: mocks.api }))
vi.mock('@/api/data', () => ({ useData: () => mocks.data }))

const conn = { id: 'c-1', name: 'ubuntu', online: true } as Connection
const folder = (id: string) =>
  ({ id, name: id, winPath: `D:\\${id}`, rules: [] }) as unknown as SyncFolder

// A tiny fake of the client's folder listing under /home/u.
function fakeClient() {
  const dirs = new Map<string, string[]>([['/home/u', ['src']]])
  mocks.api.mockImplementation(
    (method: string, url: string, body?: { path: string; name: string }) => {
      if (method === 'GET' && url.includes('/dirs?path=')) {
        const p = decodeURIComponent(url.split('path=')[1]) || '/home/u'
        return Promise.resolve({
          path: p,
          home: '/home/u',
          dirs: dirs.get(p) ?? [],
          files: 0,
        })
      }
      if (method === 'POST' && url.endsWith('/dirs') && body) {
        const p = `${body.path}/${body.name}`
        dirs.set(body.path, [...(dirs.get(body.path) ?? []), body.name])
        return Promise.resolve({ path: p })
      }
      return Promise.resolve({})
    }
  )
}

async function openDialog() {
  const screen = await render(
    <QueryClientProvider client={new QueryClient()}>
      <NewBindingDialog connection={conn} trigger={<Button>open</Button>} />
    </QueryClientProvider>
  )
  await userEvent.click(screen.getByRole('button', { name: 'open' }))
  return screen
}

describe('NewBindingDialog', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mocks.data.folders = []
    mocks.data.bindings = []
  })

  it('offers to add a sync folder when there is none', async () => {
    const screen = await openDialog()
    const dialog = screen.getByRole('dialog')

    await expect
      .element(dialog.getByText('No sync folders yet.'))
      .toBeInTheDocument()
    await expect
      .element(dialog.getByRole('button', { name: 'Add sync folder' }))
      .toBeInTheDocument()
    await expect
      .element(dialog.getByRole('button', { name: 'Close' }).first())
      .toBeInTheDocument()
    await expect
      .element(dialog.getByRole('button', { name: 'Create binding' }))
      .not.toBeInTheDocument()
    // Nothing to pick, so the client's folders are not listed.
    expect(mocks.api).not.toHaveBeenCalled()
  })

  it('says every folder is already bound when none is left', async () => {
    mocks.data.folders = [folder('projects'), folder('notes')]
    mocks.data.bindings = [
      { folderId: 'projects', connectionId: 'c-1' },
      { folderId: 'notes', connectionId: 'c-1' },
    ] as Binding[]
    const screen = await openDialog()

    await expect
      .element(
        screen.getByText('Every sync folder is already bound to ubuntu.')
      )
      .toBeInTheDocument()
  })

  it('creates a folder on the client, opens it and binds to it', async () => {
    mocks.data.folders = [folder('projects')]
    fakeClient()
    const screen = await openDialog()
    const dialog = screen.getByRole('dialog')
    await expect
      .element(dialog.getByRole('button', { name: 'src' }))
      .toBeInTheDocument()

    await userEvent.click(dialog.getByRole('button', { name: 'New folder' }))
    await userEvent.fill(dialog.getByPlaceholder('Folder name'), 'fresh')
    await userEvent.click(
      dialog.getByRole('button', { name: 'Create', exact: true })
    )

    expect(mocks.api).toHaveBeenCalledWith(
      'POST',
      '/api/connections/c-1/dirs',
      {
        path: '/home/u',
        name: 'fresh',
      }
    )
    // The picker moves into the new folder (last breadcrumb, empty listing).
    await expect
      .element(dialog.getByRole('button', { name: 'fresh' }))
      .toBeInTheDocument()
    await expect.element(dialog.getByText(/Empty folder/)).toBeInTheDocument()

    await userEvent.click(
      dialog.getByRole('button', { name: 'Create binding' })
    )
    expect(mocks.api).toHaveBeenCalledWith(
      'POST',
      '/api/connections/c-1/bindings',
      {
        folder: 'projects',
        path: '/home/u/fresh',
      }
    )
  })

  it('cancels naming a new folder with Escape without closing the dialog', async () => {
    mocks.data.folders = [folder('projects')]
    fakeClient()
    const screen = await openDialog()
    const dialog = screen.getByRole('dialog')
    await expect
      .element(dialog.getByRole('button', { name: 'src' }))
      .toBeInTheDocument()

    await userEvent.click(dialog.getByRole('button', { name: 'New folder' }))
    await userEvent.keyboard('{Escape}')

    await expect
      .element(dialog.getByPlaceholder('Folder name'))
      .not.toBeInTheDocument()
    await expect.element(dialog).toBeInTheDocument()
  })
})
