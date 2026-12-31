import { expect, it, vi } from 'vitest'
import { deleteGroup, deleteResourcePool } from '@/api/admin/groups'

const { remove } = vi.hoisted(() => ({ remove: vi.fn() }))
vi.mock('@/api/client', () => ({ apiClient: { delete: remove } }))

it('only requests monitor deletion from the resource pool entry point', async () => {
  remove.mockResolvedValue({ data: { message: 'ok' } })
  await deleteResourcePool(7)
  await deleteGroup(8)
  expect(remove.mock.calls).toEqual([
    ['/admin/groups/7', { params: { delete_monitors: true } }],
    ['/admin/groups/8']
  ])
})
