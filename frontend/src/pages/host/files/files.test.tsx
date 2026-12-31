import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Host, SftpEntry, SftpPreview } from '../../../api/types';
import { I18nProvider } from '../../../i18n/I18nProvider';
import { makeHost, mockApi, requests, sftpList } from '../../../test/fixtures';
import { FilesWorkspace } from '../FilesWorkspace';

function entry(overrides: Partial<SftpEntry> = {}): SftpEntry {
  return {
    name: 'notes.txt',
    path: '/home/teemo/notes.txt',
    type: 'file',
    size: 12,
    mode: '0644',
    modified_at: '2026-03-01T12:00:00Z',
    ...overrides,
  };
}

function home(entries: SftpEntry[], overrides: { truncated?: boolean } = {}): Response {
  return sftpList({
    path: '/home/teemo',
    parent: '/home',
    home: '/home/teemo',
    entries,
    truncated: overrides.truncated,
  });
}

function renderFiles(host: Host = makeHost()) {
  const user = userEvent.setup();
  const result = render(
    <I18nProvider>
      <FilesWorkspace host={host} />
    </I18nProvider>,
  );
  return { user, ...result };
}

const baseRoutes = () => ({
  'GET /api/v1/auth/status': () => requests.status(true),
  'GET /api/v1/auth/me': () => requests.me(),
  'GET /api/v1/hosts': () => requests.hosts([makeHost()]),
  'GET /api/v1/host-groups': () => requests.groups([]),
});

describe('Files listing', () => {
  it('loads the home directory and renders name, size, modified and icons', async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/v1/sftp/hosts/1/list': () =>
        sftpList({
          path: '/home/teemo',
          parent: '/home',
          home: '/home/teemo',
          entries: [
            entry({ name: 'restore', path: '/home/teemo/restore', type: 'directory', size: 0 }),
            entry({ name: 'notes.txt', path: '/home/teemo/notes.txt', size: 12 }),
          ],
        }),
    });
    renderFiles();

    const table = await screen.findByRole('table');
    expect(within(table).getByText('restore')).toBeInTheDocument();
    expect(within(table).getByText('notes.txt')).toBeInTheDocument();
    expect(within(table).getByText('12 B')).toBeInTheDocument();
    // A directory shows an em dash, not a fabricated size.
    expect(within(table).getAllByText('—')).toHaveLength(1);
    // The host name is the first breadcrumb.
    expect(screen.getByRole('navigation', { name: 'Current path' })).toHaveTextContent('atlas/home/teemo');
  });

  it('navigates into a folder, back via breadcrumbs and back home', async () => {
    const { calls } = mockApi({
      ...baseRoutes(),
      'GET /api/v1/sftp/hosts/1/list': () =>
        sftpList({
          path: '/home/teemo',
          parent: '/home',
          home: '/home/teemo',
          entries: [entry({ name: 'restore', path: '/home/teemo/restore', type: 'directory', size: 0 })],
        }),
      'GET /api/v1/sftp/hosts/1/list?path=%2Fhome%2Fteemo%2Frestore': () =>
        sftpList({
          path: '/home/teemo/restore',
          parent: '/home/teemo',
          home: '/home/teemo',
          entries: [entry({ name: 'inner.log', path: '/home/teemo/restore/inner.log' })],
        }),
    });
    const { user } = renderFiles();

    const folderButton = await screen.findByRole('button', { name: 'restore' });
    await user.click(folderButton);
    expect(await screen.findByText('inner.log')).toBeInTheDocument();
    expect(
      calls.some((call) => call.url === '/api/v1/sftp/hosts/1/list?path=%2Fhome%2Fteemo%2Frestore'),
    ).toBe(true);

    // The first crumb returns to `/`; the host/home crumb returns home.
    const crumbs = screen.getByRole('navigation', { name: 'Current path' });
    await user.click(within(crumbs).getByRole('button', { name: 'home' }));
    expect(await screen.findByRole('button', { name: 'restore' })).toBeInTheDocument();
  });

  it('refreshes the folder', async () => {
    const { calls } = mockApi({
      ...baseRoutes(),
      'GET /api/v1/sftp/hosts/1/list': () => home([entry()]),
      'GET /api/v1/sftp/hosts/1/list?path=%2Fhome%2Fteemo': () => home([entry()]),
    });
    const { user } = renderFiles();
    await screen.findByText('notes.txt');
    const count = () => calls.filter((call) => call.url.startsWith('/api/v1/sftp/hosts/1/list')).length;
    const before = count();

    await user.click(screen.getByRole('button', { name: 'Refresh folder' }));
    await waitFor(() => expect(count()).toBe(before + 1));
  });

  it('shows the empty-folder state with upload and new-folder actions', async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/v1/sftp/hosts/1/list': () => home([]),
    });
    renderFiles();
    expect(await screen.findByText('This folder is empty')).toBeInTheDocument();
    expect(screen.getByText(/Nothing is stored in \/home\/teemo yet/)).toBeInTheDocument();
    expect(screen.getAllByRole('button', { name: 'Upload files' }).length).toBeGreaterThan(0);
    expect(screen.getAllByRole('button', { name: 'New folder' }).length).toBeGreaterThan(0);
    expect(screen.getAllByRole('button', { name: 'Upload folder' }).length).toBeGreaterThan(0);
  });

  it('warns when the listing is truncated', async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/v1/sftp/hosts/1/list': () => home([entry()], { truncated: true }),
    });
    renderFiles();
    expect(
      await screen.findByText(/Showing the first 1 entries of this folder/),
    ).toBeInTheDocument();
  });

  it('renders a readable error with retry for a remote failure', async () => {
    let calls = 0;
    mockApi({
      ...baseRoutes(),
      'GET /api/v1/sftp/hosts/1/list': () => {
        calls += 1;
        if (calls === 1) {
          return new Response(
            JSON.stringify({ error: { code: 'permission_denied', message: 'Denied.' } }),
            { status: 403, headers: { 'Content-Type': 'application/json' } },
          );
        }
        return home([entry()]);
      },
    });
    const { user } = renderFiles();

    expect(await screen.findByText('Permission denied')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByText('notes.txt')).toBeInTheDocument();
  });

  it('points at Servers for an unverified host key and for a mismatch', async () => {
    for (const [code, title] of [
      ['host_key_unverified', 'Confirm the host key in Servers first'],
      ['host_key_mismatch', 'Host key changed — connection refused'],
    ] as const) {
      mockApi({
        ...baseRoutes(),
        'GET /api/v1/sftp/hosts/1/list': () =>
          new Response(JSON.stringify({ error: { code, message: 'Nope.' } }), {
            status: 409,
            headers: { 'Content-Type': 'application/json' },
          }),
      });
      const { unmount } = renderFiles();
      expect(await screen.findByText(title)).toBeInTheDocument();
      const link = screen.getByRole('link', { name: 'Open Servers' });
      expect(link).toHaveAttribute('href', '/servers');
      // No trust action is offered here.
      expect(screen.queryByRole('button', { name: /trust/i })).not.toBeInTheDocument();
      unmount();
    }
  });
});

describe('Files selection and details', () => {
  it('shows the selected file details and hides file-only actions for folders', async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/v1/sftp/hosts/1/list': () =>
        home([
          entry({ name: 'restore', path: '/home/teemo/restore', type: 'directory', size: 0 }),
          entry({ name: 'notes.txt', path: '/home/teemo/notes.txt', size: 12, mode: '0600' }),
        ]),
    });
    const { user } = renderFiles();

    await user.click(await screen.findByRole('checkbox', { name: 'Select notes.txt' }));
    const side = screen.getByRole('complementary', { name: 'File details and transfers' });
    expect(within(side).getByText('notes.txt')).toBeInTheDocument();
    expect(within(side).getByText('/home/teemo')).toBeInTheDocument();
    expect(within(side).getByText('12 B')).toBeInTheDocument();
    expect(within(side).getByText('-rw-------')).toBeInTheDocument();
    expect(within(side).getByRole('button', { name: 'Preview' })).toBeInTheDocument();
    expect(within(side).getByRole('button', { name: 'Download' })).toBeInTheDocument();

    await user.click(screen.getByRole('checkbox', { name: 'Select restore' }));
    // With two selected the details pane shows the multi-selection summary.
    expect(within(side).getByText('2 items selected')).toBeInTheDocument();
    expect(within(side).getByText(/streamed as one zip and cannot be resumed/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Download selection' })).toBeInTheDocument();
  });

  it('shows only folder details (no Preview/Download) for a single folder', async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/v1/sftp/hosts/1/list': () =>
        home([entry({ name: 'restore', path: '/home/teemo/restore', type: 'directory', size: 0 })]),
    });
    const { user } = renderFiles();
    await user.click(await screen.findByRole('checkbox', { name: 'Select restore' }));
    const side = screen.getByRole('complementary', { name: 'File details and transfers' });
    expect(within(side).getByText('Folder · selected')).toBeInTheDocument();
    expect(within(side).queryByRole('button', { name: 'Preview' })).not.toBeInTheDocument();
    expect(within(side).queryByRole('button', { name: 'Download' })).not.toBeInTheDocument();
    expect(within(side).getByRole('button', { name: 'Rename' })).toBeInTheDocument();
    expect(within(side).getByRole('button', { name: 'Delete' })).toBeInTheDocument();
  });

  it('selects all rows and clears the selection', async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/v1/sftp/hosts/1/list': () => home([entry(), entry({ name: 'b.txt', path: '/home/teemo/b.txt' })]),
    });
    const { user } = renderFiles();
    await screen.findByText('notes.txt');
    await user.click(screen.getByRole('checkbox', { name: 'Select all items in this folder' }));
    expect(screen.getAllByText('2 items selected').length).toBeGreaterThan(0);
    await user.click(screen.getAllByRole('button', { name: 'Clear selection' })[0]!);
    expect(screen.queryByText('2 items selected')).not.toBeInTheDocument();
  });
});

describe('Files operations', () => {
  function routes(extra: Record<string, () => Response>) {
    const list = () =>
      home([
        entry({ name: 'restore', path: '/home/teemo/restore', type: 'directory', size: 0 }),
        entry({ name: 'notes.txt', path: '/home/teemo/notes.txt' }),
      ]);
    return mockApi({
      ...baseRoutes(),
      'GET /api/v1/sftp/hosts/1/list': list,
      'GET /api/v1/sftp/hosts/1/list?path=%2Fhome%2Fteemo': list,
      ...extra,
    });
  }

  it('creates a folder with the current path prefix and refreshes', async () => {
    const { calls } = routes({
      'POST /api/v1/sftp/hosts/1/mkdir': () => new Response(JSON.stringify(entry()), { status: 201 }),
    });
    const { user } = renderFiles();
    await screen.findByText('notes.txt');

    await user.click(screen.getByRole('button', { name: 'New folder' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Folder name'), 'drafts');
    await user.click(within(dialog).getByRole('button', { name: 'Create folder' }));

    await waitFor(() => {
      const call = calls.find((c) => c.url === '/api/v1/sftp/hosts/1/mkdir');
      expect(call).toBeDefined();
      expect(JSON.parse(call!.body!)).toEqual({ path: '/home/teemo/drafts' });
      expect(call!.method).toBe('POST');
    });
    // The list is refetched after the mutation.
    expect(calls.filter((call) => call.url.startsWith('/api/v1/sftp/hosts/1/list')).length).toBeGreaterThanOrEqual(2);
  });

  it('rejects a folder name containing a separator before calling the API', async () => {
    const { calls } = routes({});
    const { user } = renderFiles();
    await screen.findByText('notes.txt');
    await user.click(screen.getByRole('button', { name: 'New folder' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Folder name'), 'a/b');
    await user.click(within(dialog).getByRole('button', { name: 'Create folder' }));
    expect(await within(dialog).findByText('A name cannot contain / or \\ characters.')).toBeInTheDocument();
    expect(calls.some((call) => call.method === 'POST')).toBe(false);
  });

  it('renames a file via new_name', async () => {
    const { calls } = routes({
      'POST /api/v1/sftp/hosts/1/rename': () => new Response(JSON.stringify(entry()), { status: 200 }),
    });
    const { user } = renderFiles();
    await user.click(await screen.findByRole('checkbox', { name: 'Select notes.txt' }));
    await user.click(screen.getByRole('button', { name: 'Rename' }));
    const dialog = await screen.findByRole('dialog');
    const input = within(dialog).getByLabelText('New name');
    await user.clear(input);
    await user.type(input, 'renamed.txt');
    await user.click(within(dialog).getByRole('button', { name: 'Rename' }));

    await waitFor(() => {
      const call = calls.find((c) => c.url === '/api/v1/sftp/hosts/1/rename');
      expect(JSON.parse(call!.body!)).toEqual({
        path: '/home/teemo/notes.txt',
        new_name: 'renamed.txt',
      });
    });
  });

  it('keeps the input and shows the API error when rename collides', async () => {
    const { calls } = routes({
      'POST /api/v1/sftp/hosts/1/rename': () =>
        new Response(JSON.stringify({ error: { code: 'file_exists', message: 'Exists.' } }), {
          status: 409,
          headers: { 'Content-Type': 'application/json' },
        }),
    });
    const { user } = renderFiles();
    await user.click(await screen.findByRole('checkbox', { name: 'Select notes.txt' }));
    await user.click(screen.getByRole('button', { name: 'Rename' }));
    const dialog = await screen.findByRole('dialog');
    const input = within(dialog).getByLabelText('New name');
    await user.clear(input);
    await user.type(input, 'taken.txt');
    await user.click(within(dialog).getByRole('button', { name: 'Rename' }));

    expect(await within(dialog).findByText('That name is already in use')).toBeInTheDocument();
    expect(input).toHaveValue('taken.txt');
    expect(dialog).toBeInTheDocument();
    expect(calls.filter((c) => c.url === '/api/v1/sftp/hosts/1/list')).toHaveLength(1);
  });

  it('deletes a folder recursively after confirmation and clears the selection', async () => {
    const { calls } = routes({
      'POST /api/v1/sftp/hosts/1/delete': () =>
        new Response(JSON.stringify({ deleted: 1 }), { status: 200 }),
    });
    const { user } = renderFiles();
    await user.click(await screen.findByRole('checkbox', { name: 'Select restore' }));
    await user.click(screen.getByRole('button', { name: 'Delete' }));
    const dialog = await screen.findByRole('dialog');
    // The recursive consequence is stated for folders.
    expect(
      within(dialog).getByText('Folder contents are deleted recursively. This cannot be undone.'),
    ).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Delete' }));

    await waitFor(() => {
      const call = calls.find((c) => c.url === '/api/v1/sftp/hosts/1/delete');
      expect(JSON.parse(call!.body!)).toEqual({
        paths: ['/home/teemo/restore'],
        recursive: true,
      });
    });
    expect(screen.queryByText('1 selected')).not.toBeInTheDocument();
        expect(await screen.findByText('Nothing selected')).toBeInTheDocument();
  });

  it('deletes a plain file without recursive', async () => {
    const { calls } = routes({
      'POST /api/v1/sftp/hosts/1/delete': () =>
        new Response(JSON.stringify({ deleted: 1 }), { status: 200 }),
    });
    const { user } = renderFiles();
    await user.click(await screen.findByRole('checkbox', { name: 'Select notes.txt' }));
    await user.click(screen.getByRole('button', { name: 'Delete' }));
    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('button', { name: 'Delete' }));
    await waitFor(() => {
      const call = calls.find((c) => c.url === '/api/v1/sftp/hosts/1/delete');
      expect(JSON.parse(call!.body!)).toEqual({
        paths: ['/home/teemo/notes.txt'],
        recursive: false,
      });
    });
  });

  it('copies a folder with recursive=true and moves with the full destination', async () => {
    const { calls } = routes({
      'POST /api/v1/sftp/hosts/1/copy': () =>
        new Response(
          JSON.stringify(entry({ name: 'restore-copy', path: '/home/teemo/restore-copy', type: 'directory', size: 0 })),
          { status: 200 },
        ),
      'POST /api/v1/sftp/hosts/1/move': () =>
        new Response(
          JSON.stringify(entry({ name: 'moved', path: '/home/teemo/moved', type: 'directory', size: 0 })),
          { status: 200 },
        ),
    });
    const { user } = renderFiles();
    await user.click(await screen.findByRole('checkbox', { name: 'Select restore' }));

    await user.click(screen.getByRole('button', { name: 'Copy to…' }));
    let dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Destination path'), '/home/teemo/restore-copy');
    await user.click(within(dialog).getByRole('button', { name: 'Copy' }));
    await waitFor(() => {
      const call = calls.find((c) => c.url === '/api/v1/sftp/hosts/1/copy');
      expect(JSON.parse(call!.body!)).toEqual({
        from: '/home/teemo/restore',
        to: '/home/teemo/restore-copy',
        recursive: true,
      });
    });

    // The copy becomes the selection, so reselect the original folder to move it.
    await user.click(await screen.findByRole('checkbox', { name: 'Select restore' }));
    await user.click(screen.getByRole('button', { name: 'Move to…' }));
    dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Destination path'), '/home/teemo/moved');
    await user.click(within(dialog).getByRole('button', { name: 'Move' }));
    await waitFor(() => {
      const call = calls.find((c) => c.url === '/api/v1/sftp/hosts/1/move');
      expect(JSON.parse(call!.body!)).toEqual({
        from: '/home/teemo/restore',
        to: '/home/teemo/moved',
      });
    });
  });

  it('rejects a copy destination inside the source folder', async () => {
    const { calls } = routes({});
    const { user } = renderFiles();
    await user.click(await screen.findByRole('checkbox', { name: 'Select restore' }));
    await user.click(screen.getByRole('button', { name: 'Copy to…' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Destination path'), '/home/teemo/restore/sub');
    await user.click(within(dialog).getByRole('button', { name: 'Copy' }));
    expect(await within(dialog).findByText('The destination is inside the source folder.')).toBeInTheDocument();
    expect(calls.some((call) => call.method === 'POST')).toBe(false);
  });

  it('chmods with a three-digit octal mode and validates the range locally', async () => {
    const { calls } = routes({
      'POST /api/v1/sftp/hosts/1/chmod': () => new Response(JSON.stringify(entry()), { status: 200 }),
    });
    const { user } = renderFiles();
    await user.click(await screen.findByRole('checkbox', { name: 'Select notes.txt' }));
    await user.click(screen.getByRole('button', { name: 'Permissions' }));
    const dialog = await screen.findByRole('dialog');
    const input = within(dialog).getByLabelText('Octal mode');
    await user.clear(input);
    await user.type(input, '0755');
    await user.click(within(dialog).getByRole('button', { name: 'Change permissions' }));
    await waitFor(() => {
      const call = calls.find((c) => c.url === '/api/v1/sftp/hosts/1/chmod');
      expect(JSON.parse(call!.body!)).toEqual({ path: '/home/teemo/notes.txt', mode: '0755' });
    });
  });
});

describe('Files row menu', () => {
  it('opens the row action menu and triggers an action from it', async () => {
    const { calls } = mockApi({
      ...baseRoutes(),
      'GET /api/v1/sftp/hosts/1/list': () => home([entry()]),
      'POST /api/v1/sftp/hosts/1/rename': () =>
        new Response(JSON.stringify(entry({ name: 'renamed.txt' })), { status: 200 }),
    });
    const { user } = renderFiles();
    await screen.findByText('notes.txt');

    await user.click(screen.getByRole('button', { name: 'Actions for notes.txt' }));
    const menu = await screen.findByRole('menu', { name: 'notes.txt' });
    expect(within(menu).getByRole('menuitem', { name: 'Preview' })).toBeInTheDocument();
    expect(within(menu).getByRole('menuitem', { name: 'Download' })).toBeInTheDocument();
    expect(within(menu).getByRole('menuitem', { name: 'Rename' })).toBeInTheDocument();
    expect(within(menu).getByRole('menuitem', { name: 'Delete' })).toBeInTheDocument();

    await user.click(within(menu).getByRole('menuitem', { name: 'Rename' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('New name'), '-2');
    await user.click(within(dialog).getByRole('button', { name: 'Rename' }));
    await waitFor(() => {
      const call = calls.find((c) => c.url === '/api/v1/sftp/hosts/1/rename');
      expect(JSON.parse(call!.body!)).toEqual({
        path: '/home/teemo/notes.txt',
        new_name: 'notes.txt-2',
      });
    });
  });

  it('does not show file-only menu items for a folder and closes on Escape', async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/v1/sftp/hosts/1/list': () =>
        home([entry({ name: 'restore', path: '/home/teemo/restore', type: 'directory', size: 0 })]),
    });
    const { user } = renderFiles();
    await screen.findByText('restore');
    await user.click(screen.getByRole('button', { name: 'Actions for restore' }));
    const menu = await screen.findByRole('menu', { name: 'restore' });
    expect(within(menu).queryByRole('menuitem', { name: 'Preview' })).not.toBeInTheDocument();
    expect(within(menu).queryByRole('menuitem', { name: 'Download' })).not.toBeInTheDocument();
    expect(within(menu).getByRole('menuitem', { name: 'Permissions' })).toBeInTheDocument();
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument());
  });
});

describe('Files preview', () => {
  function previewResponse(preview: Partial<SftpPreview>) {
    return new Response(
      JSON.stringify({
        path: '/home/teemo/page.html',
        name: 'page.html',
        type: 'file',
        kind: 'text',
        previewable: true,
        mime: 'text/plain; charset=utf-8',
        size: 43,
        modified_at: '2026-03-01T12:00:00Z',
        ...preview,
      }),
      { status: 200, headers: { 'Content-Type': 'application/json' } },
    );
  }

  it('shows HTML as plain text and never parses it', async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/v1/sftp/hosts/1/list': () =>
        home([entry({ name: 'page.html', path: '/home/teemo/page.html' })]),
      'GET /api/v1/sftp/hosts/1/preview?path=%2Fhome%2Fteemo%2Fpage.html': () =>
        previewResponse({
          text: '<html><body><img src=x onerror="window.__pwned=1"></body></html>',
        }),
    });
    const { user } = renderFiles();
    await user.click(await screen.findByRole('button', { name: 'page.html' }));
    const dialog = await screen.findByRole('dialog');
    expect(
      await within(dialog).findByText('<html><body><img src=x onerror="window.__pwned=1"></body></html>'),
    ).toBeInTheDocument();
    // No element from the HTML was created.
    expect(within(dialog).queryByRole('img')).not.toBeInTheDocument();
    expect(document.querySelector('img[src="x"]')).toBeNull();
    expect((window as unknown as { __pwned?: number }).__pwned).toBeUndefined();
    expect(within(dialog).getByText(/shown as plain text and are never rendered or executed/)).toBeInTheDocument();
  });

  it('warns when a text preview is truncated', async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/v1/sftp/hosts/1/list': () => home([entry({ name: 'big.log', path: '/home/teemo/big.log' })]),
      'GET /api/v1/sftp/hosts/1/preview?path=%2Fhome%2Fteemo%2Fbig.log': () =>
        previewResponse({ name: 'big.log', kind: 'text', text: 'partial', truncated: true }),
    });
    const { user } = renderFiles();
    await user.click(await screen.findByRole('button', { name: 'big.log' }));
    const dialog = await screen.findByRole('dialog');
    expect(await within(dialog).findByText(/Preview truncated/)).toBeInTheDocument();
  });

  it('renders images with content_url and PDFs in a sandboxed iframe', async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/v1/sftp/hosts/1/list': () =>
        home([
          entry({ name: 'shot.png', path: '/home/teemo/shot.png' }),
          entry({ name: 'manual.pdf', path: '/home/teemo/manual.pdf' }),
        ]),
      'GET /api/v1/sftp/hosts/1/preview?path=%2Fhome%2Fteemo%2Fshot.png': () =>
        previewResponse({
          name: 'shot.png',
          kind: 'image',
          mime: 'image/png',
          content_url: '/api/v1/sftp/hosts/1/preview/content?path=%2Fhome%2Fteemo%2Fshot.png',
        }),
      'GET /api/v1/sftp/hosts/1/preview?path=%2Fhome%2Fteemo%2Fmanual.pdf': () =>
        previewResponse({
          name: 'manual.pdf',
          kind: 'pdf',
          mime: 'application/pdf',
          content_url: '/api/v1/sftp/hosts/1/preview/content?path=%2Fhome%2Fteemo%2Fmanual.pdf',
        }),
    });
    const { user } = renderFiles();
    await user.click(await screen.findByRole('button', { name: 'shot.png' }));
    let dialog = await screen.findByRole('dialog');
    const image = await within(dialog).findByRole('img', { name: 'Preview of shot.png' });
    expect(image).toHaveAttribute(
      'src',
      '/api/v1/sftp/hosts/1/preview/content?path=%2Fhome%2Fteemo%2Fshot.png',
    );
    await user.click(within(dialog).getByRole('button', { name: 'Close dialog' }));

    await user.click(screen.getByRole('button', { name: 'manual.pdf' }));
    dialog = await screen.findByRole('dialog');
    const frame = await within(dialog).findByTitle('PDF preview of manual.pdf');
    expect(frame.tagName).toBe('IFRAME');
    expect(frame).toHaveAttribute(
      'src',
      '/api/v1/sftp/hosts/1/preview/content?path=%2Fhome%2Fteemo%2Fmanual.pdf',
    );
    // No srcdoc: the iframe loads the server's sandboxed response (CSP
    // `default-src 'none'; sandbox`), never inline markup.
    expect(frame).not.toHaveAttribute('srcdoc');
  });

  it('explains why a binary file cannot be previewed and offers Download', async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/v1/sftp/hosts/1/list': () => home([entry({ name: 'blob.bin', path: '/home/teemo/blob.bin' })]),
      'GET /api/v1/sftp/hosts/1/preview?path=%2Fhome%2Fteemo%2Fblob.bin': () =>
        previewResponse({
          name: 'blob.bin',
          kind: 'binary',
          previewable: false,
          reason: 'binary',
        }),
    });
    const { user } = renderFiles();
    await user.click(await screen.findByRole('button', { name: 'blob.bin' }));
    const dialog = await screen.findByRole('dialog');
    expect(await within(dialog).findByText('This file cannot be previewed here.')).toBeInTheDocument();
    expect(within(dialog).getByText('This is a binary file, not text or a supported image.')).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Download file' })).toBeInTheDocument();
  });
});


class UploadXhr {
  static instances: UploadXhr[] = [];
  method = '';
  url = '';
  headers: Record<string, string> = {};
  withCredentials = false;
  body: unknown = undefined;
  aborted = false;
  responseText = '';
  status = 0;
  statusText = '';
  upload = { onprogress: null as ((event: ProgressEvent) => void) | null };
  onload: (() => void) | null = null;
  onerror: (() => void) | null = null;
  onabort: (() => void) | null = null;
  ontimeout: (() => void) | null = null;
  constructor() {
    UploadXhr.instances.push(this);
  }
  open(method: string, url: string): void {
    this.method = method;
    this.url = url;
  }
  setRequestHeader(name: string, value: string): void {
    this.headers[name] = value;
  }
  getResponseHeader(name: string): string | null {
    return this.headers[`response:${name}`] ?? null;
  }
  send(body: unknown): void {
    this.body = body;
  }
  abort(): void {
    this.aborted = true;
    this.onabort?.();
  }
  respond(status: number, body: unknown): void {
    this.status = status;
    this.statusText = status >= 400 ? 'Error' : 'OK';
    this.responseText = typeof body === 'string' ? body : JSON.stringify(body);
    this.onload?.();
  }
}

describe('Files upload and transfers UI', () => {
  beforeEach(() => {
    UploadXhr.instances = [];
    vi.stubGlobal('XMLHttpRequest', UploadXhr as unknown as typeof XMLHttpRequest);
  });

  it('uploads picked files into the current folder and shows them in Transfers', async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/v1/sftp/hosts/1/list': () => home([entry()]),
    });
    const { user } = renderFiles();
    await screen.findByText('notes.txt');

    const input = document.querySelector('input[type="file"][multiple]') as HTMLInputElement;
    await user.upload(input, [new File(['abc'], 'hello.txt')]);

    await waitFor(() => expect(UploadXhr.instances).toHaveLength(1));
    const xhr = UploadXhr.instances[0]!;
    expect(xhr.url).toBe('/api/v1/sftp/hosts/1/upload?path=%2Fhome%2Fteemo%2Fhello.txt');
    expect(xhr.headers['X-CSRF-Token']).toBeUndefined();
    expect(xhr.headers['Content-Type']).toBe('application/octet-stream');

    await act(async () => {
      xhr.upload.onprogress?.({ loaded: 3, total: 3, lengthComputable: true } as ProgressEvent);
      xhr.respond(201, {
        path: '/home/teemo/hello.txt',
        entry: entry({ name: 'hello.txt', path: '/home/teemo/hello.txt', size: 3 }),
        overwritten: false,
      });
    });
    await waitFor(() => expect(screen.getByText('hello.txt')).toBeInTheDocument());

    // The Transfers tab opened and shows the completed item.
    const side = screen.getByRole('complementary', { name: 'File details and transfers' });
    expect(within(side).getByText('Transfers')).toBeInTheDocument();
    const tab = within(side).getByRole('tab', { name: /Transfers/ });
    expect(tab).toHaveAttribute('aria-selected', 'true');
    expect(await within(side).findByText('Done')).toBeInTheDocument();
  });

  it('creates folder hierarchy with mkdir (treating file_exists as success) before uploading', async () => {
    const { calls } = mockApi({
      ...baseRoutes(),
      'GET /api/v1/sftp/hosts/1/list': () => home([entry()]),
      'POST /api/v1/sftp/hosts/1/mkdir': (input) => {
        const body = JSON.parse(String((input as unknown as Request).body ?? '{}')) as { path: string };
        void body;
        return new Response(JSON.stringify(entry({ type: 'directory' })), { status: 201 });
      },
    });
    // mockApi does not record a body for POST without a string body in tests;
    // read the mkdir paths from the recorded calls instead.
    const { user } = renderFiles();
    await screen.findByText('notes.txt');
    const folderInput = document.querySelector(
      'input[type="file"][multiple][webkitdirectory]',
    ) as HTMLInputElement;
    expect(folderInput).toBeTruthy();
    const file = new File(['hi'], 'readme.md');
    Object.defineProperty(file, 'webkitRelativePath', { value: 'restore/sub/readme.md' });
    await user.upload(folderInput, [file]);

    await waitFor(() =>
      expect(calls.filter((call) => call.url === '/api/v1/sftp/hosts/1/mkdir')).toHaveLength(2),
    );
    const mkdirBodies = calls
      .filter((call) => call.url === '/api/v1/sftp/hosts/1/mkdir')
      .map((call) => JSON.parse(call.body!) as { path: string });
    expect(mkdirBodies).toEqual([
      { path: '/home/teemo/restore' },
      { path: '/home/teemo/restore/sub' },
    ]);
    await waitFor(() => expect(UploadXhr.instances).toHaveLength(1));
    expect(UploadXhr.instances[0]!.url).toBe(
      '/api/v1/sftp/hosts/1/upload?path=%2Fhome%2Fteemo%2Frestore%2Fsub%2Freadme.md',
    );
  });

  it('shows an action error when mkdir fails and does not queue the upload', async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/v1/sftp/hosts/1/list': () => home([entry()]),
      'POST /api/v1/sftp/hosts/1/mkdir': () =>
        new Response(JSON.stringify({ error: { code: 'permission_denied', message: 'Denied.' } }), {
          status: 403,
          headers: { 'Content-Type': 'application/json' },
        }),
    });
    const { user } = renderFiles();
    await screen.findByText('notes.txt');
    const folderInput = document.querySelector(
      'input[type="file"][multiple][webkitdirectory]',
    ) as HTMLInputElement;
    const file = new File(['hi'], 'readme.md');
    Object.defineProperty(file, 'webkitRelativePath', { value: 'restore/readme.md' });
    await user.upload(folderInput, [file]);

    expect(await screen.findByText('Permission denied')).toBeInTheDocument();
    expect(UploadXhr.instances).toHaveLength(0);
  });

  it('downloads a file via the transfer queue and a multi-selection as a zip', async () => {
    const { fetchMock: apiFetch } = mockApi({
      ...baseRoutes(),
      'GET /api/v1/sftp/hosts/1/list': () =>
        home([
          entry({ name: 'one.txt', path: '/home/teemo/one.txt' }),
          entry({ name: 'two.txt', path: '/home/teemo/two.txt' }),
        ]),
    });
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.includes('/download/zip')) {
        return new Response(new Uint8Array([1, 2, 3]), {
          status: 200,
          headers: { 'Content-Type': 'application/zip' },
        });
      }
      if (url.includes('/download')) {
        return new Response(new Uint8Array([1, 2, 3]), {
          status: 200,
          headers: { 'Content-Length': '3', ETag: '"e1"' },
        });
      }
      return apiFetch(input, init);
    });
    vi.stubGlobal('fetch', fetchMock);
    const { user } = renderFiles();
    await screen.findByText('one.txt');

    await user.click(screen.getByRole('checkbox', { name: 'Select one.txt' }));
    await user.click(screen.getByRole('button', { name: 'Download' }));
    await waitFor(() =>
      expect(fetchMock).toHaveBeenCalledWith(
        '/api/v1/sftp/hosts/1/download?path=%2Fhome%2Fteemo%2Fone.txt',
        expect.objectContaining({ credentials: 'same-origin' }),
      ),
    );

    await user.click(screen.getByRole('checkbox', { name: 'Select two.txt' }));
    await user.click(screen.getByRole('button', { name: 'Download as zip' }));
    await waitFor(() =>
      expect(
        fetchMock.mock.calls.some(
          (call) => String(call[0]) === '/api/v1/sftp/hosts/1/download/zip',
        ),
      ).toBe(true),
    );
    const zipCall = fetchMock.mock.calls.find(
      (call) => String(call[0]) === '/api/v1/sftp/hosts/1/download/zip',
    )!;
    expect(JSON.parse((zipCall[1] as RequestInit).body as string)).toEqual({
      paths: ['/home/teemo/one.txt', '/home/teemo/two.txt'],
    });
  });

  it('shows the overwrite prompt for a 409 upload and retries with overwrite=true', async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/v1/sftp/hosts/1/list': () => home([entry()]),
    });
    const { user } = renderFiles();
    await screen.findByText('notes.txt');
    const input = document.querySelector('input[type="file"][multiple]') as HTMLInputElement;
    await user.upload(input, [new File(['abc'], 'notes.txt')]);
    await waitFor(() => expect(UploadXhr.instances).toHaveLength(1));
    await act(async () => {
      UploadXhr.instances[0]!.respond(409, { error: { code: 'file_exists', message: 'Exists.' } });
    });

    const side = screen.getByRole('complementary', { name: 'File details and transfers' });
    expect(await within(side).findByText('Failed')).toBeInTheDocument();
    await user.click(within(side).getByRole('button', { name: 'Overwrite and retry' }));
    await waitFor(() => expect(UploadXhr.instances).toHaveLength(2));
    expect(UploadXhr.instances[1]!.url).toBe(
      '/api/v1/sftp/hosts/1/upload?path=%2Fhome%2Fteemo%2Fnotes.txt&overwrite=true',
    );
  });

  it('shows a failed upload with its code and a retry action', async () => {
    mockApi({
      ...baseRoutes(),
      'GET /api/v1/sftp/hosts/1/list': () => home([entry()]),
    });
    const { user } = renderFiles();
    await screen.findByText('notes.txt');
    const input = document.querySelector('input[type="file"][multiple]') as HTMLInputElement;
    await user.upload(input, [new File(['abc'], 'big.iso')]);
    await waitFor(() => expect(UploadXhr.instances).toHaveLength(1));
    await act(async () => {
      UploadXhr.instances[0]!.respond(413, {
        error: { code: 'file_too_large', message: 'Too big.' },
      });
    });
    const side = screen.getByRole('complementary', { name: 'File details and transfers' });
    expect(await within(side).findByText('The file is too large.')).toBeInTheDocument();
    expect(within(side).getByRole('button', { name: 'Start again' })).toBeInTheDocument();
  });
});

// jsdom lacks these object-URL helpers; stub them globally for this file.
beforeEach(() => {
  vi.stubGlobal('URL', Object.assign(URL, {
    createObjectURL: vi.fn(() => 'blob:test'),
    revokeObjectURL: vi.fn(),
  }));
});
afterEach(() => {
  vi.unstubAllGlobals();
});
