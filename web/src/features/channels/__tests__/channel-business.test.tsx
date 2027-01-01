import { fireEvent, render, screen } from '@testing-library/react'
import { expect, it, vi } from 'vitest'

import { ChannelBusiness } from '../components/channel-business'

vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key: string) => key, i18n: { language: 'en' } }),
}))
vi.mock('@/lib/api', () => ({
  api: {
    get: async () => ({
      data: {
        success: true,
        data: {
          settings: {
            Rules: [],
            Monitor: 'api',
            SyncFailures: 3,
            Minutes: 10,
            Warning: 5,
            Stop: 0,
            Capacity: 1,
            Failures: 4,
            Cooldown: 60,
            Resume: true,
          },
          state: { Checked: 100, Amount: 10, Failures: 1 },
          summary: { Calls: 1, Covered: 0, Spend: 0, Retry: 0 },
        },
      },
    }),
  },
}))

it('keeps the last balance visible and marks it stale after a failed sync', async () => {
  render(<ChannelBusiness id={1} name='Test' close={vi.fn()} />)
  fireEvent.click(await screen.findByText('Balance & routing'))
  expect(screen.getByText(/\$10/)).toHaveTextContent('Balance may be stale')
  expect(screen.getByLabelText('Sync failure alert threshold')).toHaveValue(3)
})
