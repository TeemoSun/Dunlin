import { act, screen, waitFor } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { makeGroup, makeHost, mockApi, requests } from '../test/fixtures';
import { renderApp } from '../test/renderApp';
import { navigate } from './router';

describe('history integration', () => {
  it('keeps the route in sync with the browser back action', async () => {
    mockApi({
      'GET /api/v1/auth/status': () => requests.status(true),
      'GET /api/v1/auth/me': () => requests.me(),
      'GET /api/v1/hosts': () => requests.hosts([makeHost()]),
      'GET /api/v1/host-groups': () => requests.groups([makeGroup()]),
      'GET /api/v1/terminal/sessions': () => requests.terminalSessions([]),
    });
    renderApp('/hosts/1');
    await screen.findByRole('heading', { name: 'atlas' });

    act(() => {
      navigate('/hosts/1/files');
    });
    expect(await screen.findByText('Files arrive in a later phase')).toBeInTheDocument();
    expect(window.location.pathname).toBe('/hosts/1/files');

    await act(async () => {
      window.history.back();
    });

    await waitFor(() => expect(window.location.pathname).toBe('/hosts/1'));
    // The terminal view is real now; with no sessions it shows its empty state.
    expect(await screen.findByText('No open sessions on atlas')).toBeInTheDocument();
  });

  it('ignores navigation targets that are not in-app paths', () => {
    navigate('/hosts/1');
    expect(window.location.pathname).toBe('/hosts/1');
    navigate('https://example.com/phish');
    navigate('//example.com/phish');
    expect(window.location.pathname).toBe('/hosts/1');
  });
});
