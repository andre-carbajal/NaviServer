import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { api } from '../services/api';
import PublicServer from './PublicServer';

vi.mock('../services/api', () => ({
  api: {
    getPublicServerInfo: vi.fn(),
    getServerIconUrl: vi.fn(() => '/icon'),
  },
}));

const info = {
  name: 'Public server',
  version: '1.0',
  loader: 'none',
  status: 'RUNNING',
  id: 'server-1',
  onlinePlayers: 3,
  maxPlayers: 10,
  capabilities: { players: false },
};

function renderPage() {
  return render(
    <MemoryRouter initialEntries={['/public/token']}>
      <Routes>
        <Route path="/public/:token" element={<PublicServer />} />
      </Routes>
    </MemoryRouter>,
  );
}

beforeEach(() => {
  vi.mocked(api.getPublicServerInfo).mockResolvedValue({ data: info } as never);
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('public server capability summary', () => {
  it('omits player data unless the type explicitly supports players', async () => {
    renderPage();

    expect(await screen.findByText('RUNNING')).toBeTruthy();
    expect(screen.queryByText('Players Online')).toBeNull();
  });

  it('shows player data when the type explicitly supports it', async () => {
    vi.mocked(api.getPublicServerInfo).mockResolvedValue({
      data: { ...info, capabilities: { players: true } },
    } as never);
    renderPage();

    expect(await screen.findByText('3 / 10')).toBeTruthy();
    expect(screen.getByText('Players Online')).toBeTruthy();
  });
});
