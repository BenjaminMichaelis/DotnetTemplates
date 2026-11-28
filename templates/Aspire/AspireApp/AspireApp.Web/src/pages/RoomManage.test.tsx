import { beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { apiClient } from '@/services/apiClient'
import { renderWithProviders } from '@/test/renderWithProviders'
import type { QuestionDto, RoomDto } from '@/types'
import RoomManage from './RoomManage'

vi.mock('@/services/apiClient', () => ({
  apiClient: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
}))
vi.mock('@/hooks/useRoomHub', () => ({ useRoomHub: vi.fn() }))

const room: RoomDto = {
  id: 'room-1',
  friendlyName: 'demo',
  createdByUserId: 'user-1',
  createdDate: '2026-01-01T00:00:00Z',
}

const pendingQuestion: QuestionDto = {
  id: 'q-1',
  roomId: room.id,
  questionText: 'What is Aspire?',
  authorName: 'Alice',
  isAnswered: false,
  isApproved: false,
  createdDate: '2026-01-01T00:00:00Z',
}

describe('RoomManage', () => {
  beforeEach(() => {
    vi.mocked(apiClient.get).mockImplementation(async (url: string) => {
      if (url === '/api/auth/user') throw new Error('not needed')
      if (url === `/api/rooms/name/${room.friendlyName}`) return room
      if (url === `/api/rooms/${room.id}/questions`) return [pendingQuestion]
      throw new Error(`Unexpected GET ${url}`)
    })
    vi.mocked(apiClient.put).mockReset().mockResolvedValue(undefined)
  })

  it('exposes icon-only actions as named buttons', async () => {
    const user = userEvent.setup()
    renderWithProviders(<RoomManage />, {
      route: `/room/${room.friendlyName}/manage`,
      path: '/room/:friendlyName/manage',
    })

    const row = (await screen.findByText('What is Aspire?')).closest('tr')!
    await user.click(within(row).getByRole('button', { name: 'Approve question from Alice' }))
    expect(within(row).getByRole('button', { name: 'Delete question from Alice' })).toBeInTheDocument()

    expect(apiClient.put).toHaveBeenCalledWith(`/api/rooms/${room.id}/questions/${pendingQuestion.id}/approve`)
  })

  it('renders "View Public Room" as a link to the public room', async () => {
    renderWithProviders(<RoomManage />, {
      route: `/room/${room.friendlyName}/manage`,
      path: '/room/:friendlyName/manage',
    })

    expect(await screen.findByRole('link', { name: /view public room/i })).toHaveAttribute(
      'href',
      `/room/${room.friendlyName}`
    )
  })
})
