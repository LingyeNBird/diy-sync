import { toast } from 'sonner'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { handleServerError } from './handle-server-error'

vi.mock('sonner', () => ({ toast: { error: vi.fn() } }))

describe('handleServerError', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('shows the error message as the toast description', () => {
    handleServerError(new Error('folder is busy'))

    expect(toast.error).toHaveBeenCalledWith('The server refused this action', {
      description: 'folder is busy',
    })
  })

  it('shows no description for values that are not errors', () => {
    handleServerError('boom')

    expect(toast.error).toHaveBeenCalledWith('The server refused this action', {
      description: undefined,
    })
  })
})
