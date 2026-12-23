/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { PropsWithChildren } from 'react'
import { expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { UserSubscriptionsDialog } from '../dialogs/user-subscriptions-dialog'

function withClient() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0 } },
  })
  return function Wrapper({ children }: PropsWithChildren) {
    return <QueryClientProvider client={client}>{children}</QueryClientProvider>
  }
}

it('keeps the current user’s subscriptions when the previous response arrives late', async () => {
  let finishFirst!: () => void
  const first = new Promise<void>((resolve) => {
    finishFirst = resolve
  })
  vi.spyOn(api, 'get').mockImplementation(async (path) => {
    if (path === '/api/subscription/admin/plans') {
      return {
        data: { success: true, data: [{ plan: { id: 1, title: 'Basic' } }] },
      }
    }
    if (path === '/api/subscription/admin/users/1/subscriptions') {
      await first
      return { data: { success: true, data: [] } }
    }
    expect(path).toBe('/api/subscription/admin/users/2/subscriptions')
    return {
      data: {
        success: true,
        data: [{ subscription: { id: 2, plan_id: 1, status: 'active' } }],
      },
    }
  })
  const { rerender } = render(
    <UserSubscriptionsDialog open user={{ id: 1 }} onOpenChange={() => {}} />,
    { wrapper: withClient() }
  )
  rerender(
    <UserSubscriptionsDialog open user={{ id: 2 }} onOpenChange={() => {}} />
  )
  expect(await screen.findByRole('cell', { name: /Basic/ })).toBeVisible()
  await act(async () => finishFirst())
  expect(screen.getByRole('cell', { name: /Basic/ })).toBeVisible()
  expect(screen.getByRole('table').closest('.shrink-0')).toBeInTheDocument()
})

it('clears the selected plan when the subscription drawer reopens', async () => {
  vi.spyOn(api, 'get').mockImplementation(async (path) => ({
    data: {
      success: true,
      data: path.endsWith('/plans')
        ? [{ plan: { id: 1, title: 'Basic' } }]
        : [],
    },
  }))
  const user = userEvent.setup()
  const props = { user: { id: 1 }, onOpenChange: vi.fn() }
  const { rerender } = render(<UserSubscriptionsDialog open {...props} />, {
    wrapper: withClient(),
  })
  await screen.findByText('No subscription records')
  await user.click(screen.getByRole('combobox'))
  await user.click(await screen.findByRole('option', { name: /Basic/ }))
  expect(screen.getByRole('button', { name: 'Add subscription' })).toBeEnabled()
  rerender(<UserSubscriptionsDialog open={false} {...props} />)
  rerender(<UserSubscriptionsDialog open {...props} />)
  expect(
    await screen.findByRole('button', { name: 'Add subscription' })
  ).toBeDisabled()
})
