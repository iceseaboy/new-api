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
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { SubscriptionsMutateDrawer } from '../subscriptions-mutate-drawer'
import { SubscriptionsProvider } from '../subscriptions-provider'

it('enables Pancake product creation only with a title and positive price', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({ data: { success: true, data: [] } })
  const user = userEvent.setup()
  render(
    <QueryClientProvider client={new QueryClient()}>
      <SubscriptionsProvider>
        <SubscriptionsMutateDrawer open onOpenChange={() => {}} />
      </SubscriptionsProvider>
    </QueryClientProvider>
  )
  const create = await screen.findByRole('button', { name: '+ Create' })
  const title = screen.getByRole('textbox', { name: 'Plan Title' })
  const price = screen.getByRole('spinbutton', { name: 'Plan Price' })
  expect(create).toBeDisabled()
  await user.type(title, 'Basic')
  expect(create).toBeDisabled()
  await user.type(price, '5')
  expect(create).toBeEnabled()
  await user.clear(title)
  expect(create).toBeDisabled()
})
