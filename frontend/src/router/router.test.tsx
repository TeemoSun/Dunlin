import { act, screen, waitFor } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { makeGroup, makeHost, mockApi, requests, sftpList } from '../test/fixtures';
import { renderApp } from '../test/renderApp';
import { navigate } from './router';

function sftpHome() {
  return sftpList({
    path: '/home/teemo',
    parent: '/home',
    home: '/home/teemo',
    entries: [
      {
        name: 'notes.txt',
        path: '/home/teemo/notes.txt',
        type: 'file',
        size: 12,
        mode: '0644',
        modified_at: '2026-03-01T12:00:00Z',
      },
    ],
  });
}

describe('history integration', () => {
  it('keeps the route in sync with the browser back action', async () => {
    mockApi({
      'GET /api/v1/auth/status': () => requests.status(true),
      'GET /api/v1/auth/me': () => requests.me(),
      'GET /api/v1/hosts': () => requests.hosts([makeHost()]),
      'GET /api/v1/host-groups': () => requests.groups([makeGroup()]),
      'GET /api/v1/terminal/sessions': () => requests.terminalSessions([]),
      'GET /api/v1/sftp/hosts/1/list': () => sftpHome(),
    });
    renderApp('/hosts/1');
    await screen.findByRole('heading', { name: 'atlas' });

    act(() => {
      navigate('/hosts/1/files');
    });
    expect(await screen.findByText('notes.txt')).toBeInTheDocument();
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
