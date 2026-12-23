import { beforeEach, describe, expect, it, vi } from 'vitest'
import { syncGroupModels } from '../admin/channels'

const { post, get } = vi.hoisted(() => ({ post: vi.fn(), get: vi.fn() }))
vi.mock('../client', () => ({ apiClient: { post, get } }))

describe('channel pricing group models', () => {
  beforeEach(() => vi.resetAllMocks())

  it('requests the current platform and selected group IDs together', async () => {
    post.mockResolvedValue({ data: { models: ['alpha'] } })
    await expect(syncGroupModels('openai', [2, 3])).resolves.toEqual({ models: ['alpha'] })
    expect(post).toHaveBeenCalledWith('/admin/channels/pricing/sync-group-models', { platform: 'openai', group_ids: [2, 3] })
    expect(get).not.toHaveBeenCalled()
  })

  it('only falls back on an older server when every selected group is listed', async () => {
    post.mockRejectedValue({ status: 404 })
    get.mockResolvedValue({ data: [
      { group: { id: 2 }, supported_models: [{ name: 'alpha', platform: 'openai' }, { name: 'beta', platform: 'gemini' }] },
      { group: { id: 4 }, supported_models: [{ name: 'other', platform: 'openai' }] }
    ] })
    await expect(syncGroupModels('openai', [2])).resolves.toEqual({ models: ['alpha'] })
    await expect(syncGroupModels('openai', [2, 3])).resolves.toBeNull()
    expect(get).toHaveBeenCalledWith('/channels/available', expect.anything())
  })

  it('does not mask group lookup errors or permission failures', async () => {
    for (const error of [{ status: 404, code: 404 }, { status: 403 }]) {
      post.mockRejectedValue(error)
      await expect(syncGroupModels('openai', [2])).rejects.toBe(error)
    }
    expect(get).not.toHaveBeenCalled()
  })
})
