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
import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it } from 'vitest'

import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { UserAuthForm } from '../sign-in/components/user-auth-form'
import { SignUpForm } from '../sign-up/components/sign-up-form'

it.each([
  { page: 'sign in', component: UserAuthForm },
  { page: 'sign up', component: SignUpForm },
])(
  'requires fresh consent on $page when terms are re-enabled',
  async ({ component }) => {
    const client = new QueryClient()
    const status = { user_agreement_enabled: true, github_oauth: true }
    client.setQueryData(STATUS_QUERY_KEY, status)
    const router = createRouter({
      routeTree: createRootRoute({ component }),
      history: createMemoryHistory({ initialEntries: ['/'] }),
    })
    render(
      <QueryClientProvider client={client}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    )
    const login = await screen.findByRole('button', { name: /GitHub/ })
    expect(login).toBeDisabled()
    await userEvent.setup().click(screen.getByRole('checkbox'))
    expect(login).toBeEnabled()

    client.setQueryData(STATUS_QUERY_KEY, {
      ...status,
      user_agreement_enabled: false,
    })
    await waitFor(() => expect(screen.queryByRole('checkbox')).toBeNull())
    expect(login).toBeEnabled()
    client.setQueryData(STATUS_QUERY_KEY, status)
    expect(await screen.findByRole('checkbox')).not.toBeChecked()
    expect(login).toBeDisabled()
  }
)
