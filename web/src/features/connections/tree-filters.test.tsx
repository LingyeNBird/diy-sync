import { useState } from 'react'
import { describe, expect, it } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import type { AnnotatedNode } from '@/lib/status'
import type { ItemStatus } from '@/lib/types'
import { FileTree } from '@/components/file-tree'
import { NameFilter, StatusFilter } from './tree-filters'

const counts = {
  win: 1,
  wsl: 1,
  inScope: 1,
  conflicts: 0,
  excluded: 0,
  syncing: 0,
}
const at = { size: 10, mtime: '2026-01-01T00:00:00Z' }

function file(path: string, status: ItemStatus): AnnotatedNode {
  return {
    name: path.split('/').pop()!,
    path,
    kind: 'file',
    status,
    counts,
    win: at,
    wsl: at,
  }
}

const nodes: AnnotatedNode[] = [
  {
    name: 'docs',
    path: 'docs',
    kind: 'dir',
    status: 'synced',
    counts,
    children: [file('docs/guide.md', 'synced')],
  },
  file('main.go', 'conflict'),
  file('notes.txt', 'synced'),
  file('build.log', 'excluded'),
]

// The detail page wires the filters the same way: state lives above the tree.
function Harness() {
  const [query, setQuery] = useState('')
  const [statuses, setStatuses] = useState<Set<ItemStatus>>(() => new Set())
  const count = (s: ItemStatus) => nodes.filter((n) => n.status === s).length
  return (
    <div style={{ height: 400, display: 'flex', flexDirection: 'column' }}>
      <FileTree
        nodes={nodes}
        query={query}
        statuses={statuses}
        onSelect={() => {}}
        nameFilter={<NameFilter query={query} onChange={setQuery} />}
        statusFilter={
          <StatusFilter
            statuses={statuses}
            onChange={setStatuses}
            count={count}
          />
        }
      />
    </div>
  )
}

describe('file tree header filters', () => {
  it('filters rows by path from the name column header and clears from the chip', async () => {
    const screen = await render(<Harness />)
    await expect.element(screen.getByText('main.go')).toBeInTheDocument()

    await userEvent.click(
      screen.getByRole('button', { name: 'Filter by path…' })
    )
    await userEvent.fill(screen.getByPlaceholder('Filter by path…'), 'guide')
    await userEvent.keyboard('{Escape}')

    // The nested match shows with its folder opened; the rest are hidden.
    await expect.element(screen.getByText('guide.md')).toBeInTheDocument()
    await expect.element(screen.getByText('main.go')).not.toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Clear' }))
    await expect.element(screen.getByText('main.go')).toBeInTheDocument()
    await expect.element(screen.getByText('guide.md')).not.toBeInTheDocument()
  })

  it('filters rows by one or more statuses from the status column header', async () => {
    const screen = await render(<Harness />)
    const trigger = screen.getByRole('button', { name: 'Filter by status' })

    await userEvent.click(trigger)
    await userEvent.click(
      screen.getByRole('menuitemcheckbox', { name: /Conflict/ })
    )

    // The menu stays open so several statuses can be picked in one go.
    await userEvent.click(
      screen.getByRole('menuitemcheckbox', { name: /Excluded/ })
    )
    await userEvent.keyboard('{Escape}')

    await expect.element(trigger).toHaveTextContent('2')
    await expect.element(screen.getByText('main.go')).toBeInTheDocument()
    await expect.element(screen.getByText('build.log')).toBeInTheDocument()
    await expect.element(screen.getByText('notes.txt')).not.toBeInTheDocument()

    await userEvent.click(trigger)
    await userEvent.click(screen.getByRole('menuitem', { name: 'Clear' }))
    await expect.element(screen.getByText('notes.txt')).toBeInTheDocument()
  })

  it('shows the per-status counts in the menu', async () => {
    const screen = await render(<Harness />)
    await userEvent.click(
      screen.getByRole('button', { name: 'Filter by status' })
    )
    await expect
      .element(screen.getByRole('menuitemcheckbox', { name: /Synced/ }))
      .toHaveTextContent('2')
  })
})
