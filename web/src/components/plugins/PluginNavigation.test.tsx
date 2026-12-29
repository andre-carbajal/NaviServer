import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'bun:test';
import { MemoryRouter, Route, Routes } from 'react-router-dom';

import { GlobalPluginScreen, PluginNavigation } from './PluginNavigation';

vi.mock('../../hooks/usePluginContributions', () => ({
  useContributions: () => [
    {
      pluginId: 'example-plugin',
      version: '2.0.0',
      ui: [
        {
          id: 'status-page',
          title: 'Status page',
          scope: 'global',
          path: 'ui/status.html',
        },
      ],
    },
  ],
}));
vi.mock('./PluginScreen', () => ({
  PluginScreen: ({
    pluginId,
    version,
  }: {
    pluginId: string;
    version: string;
  }) => (
    <div data-testid="plugin-screen">
      {pluginId}@{version}
    </div>
  ),
}));

afterEach(cleanup);

describe('global plugin navigation', () => {
  it('routes a declared global contribution to its versioned screen', () => {
    const onNavigate = vi.fn();
    render(
      <MemoryRouter initialEntries={['/']}>
        <PluginNavigation onNavigate={onNavigate} />
        <Routes>
          <Route
            path="/extensions/:pluginId/:contributionId"
            element={<GlobalPluginScreen />}
          />
        </Routes>
      </MemoryRouter>,
    );

    fireEvent.click(screen.getByRole('link', { name: 'Status page' }));
    expect(onNavigate).toHaveBeenCalledOnce();
    expect(screen.getByRole('heading', { name: 'Status page' })).toBeTruthy();
    expect(screen.getByTestId('plugin-screen').textContent).toBe(
      'example-plugin@2.0.0',
    );
  });
});
