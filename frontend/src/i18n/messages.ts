export type Lang = 'en' | 'zh';

export const en = {
  'common.retry': 'Try again',
  'common.loading': 'Loading…',
  'common.planned': 'Planned for a later phase',

  'theme.label': 'Theme',
  'theme.system': 'System',
  'theme.light': 'Light',
  'theme.dark': 'Dark',
  'theme.toggleLabel': 'Theme: {mode}. Switch to {next}.',

  'language.label': 'Language',
  'language.en': 'English',
  'language.zh': '中文',
  'language.toggleLabel': 'Switch language to {language}',

  'boot.restoring': 'Restoring your session…',
  'boot.error.title': 'Cannot reach the Dunlin server',
  'boot.error.text': 'The server did not answer. Check that Dunlin is running, then try again.',

  'auth.aside.label': 'About Dunlin',
  'auth.statement': 'A terminal you can leave and come back to.',
  'auth.aside.note': 'SSH sessions live on your Dunlin server, not in this browser tab.',
  'auth.fact.deployment': 'Deployment',
  'auth.fact.deploymentValue': 'Self-hosted · single admin',
  'auth.fact.access': 'Access',
  'auth.fact.accessValue': 'Password + TOTP',
  'auth.fact.hostKeys': 'Host keys',
  'auth.fact.hostKeysValue': 'Pinned on first connection',
  'auth.aside.foot': 'Dunlin · self-hosted · single admin',
  'auth.topNote': 'Dunlin · access',

  'setup.title': 'Set up Dunlin',
  'setup.lede':
    'Create the single admin account for this server. Setup runs once; after this you sign in here.',
  'setup.username.label': 'Username',
  'setup.username.hint': '3–32 characters: letters, numbers, dot, underscore or hyphen.',
  'setup.password.label': 'Password',
  'setup.password.hint': '12–256 characters. Spaces count and are not trimmed.',
  'setup.token.label': 'Setup token',
  'setup.token.hint':
    'Required because this deployment sets DUNLIN_SETUP_TOKEN. Copy it from the server environment.',
  'setup.token.off':
    'No setup token is required on this deployment. If DUNLIN_SETUP_TOKEN is set, this form asks for it here.',
  'setup.submit': 'Create admin and sign in',
  'setup.submitting': 'Creating admin…',
  'setup.foot': 'Dunlin cannot email a reset link. Keep this password in a password manager.',
  'setup.error.username':
    'Use 3–32 characters: letters, numbers, dot, underscore or hyphen.',
  'setup.error.password': 'Use 12–256 characters. Spaces count toward the length.',
  'setup.error.token': 'Enter the setup token configured for this deployment.',

  'login.title': 'Sign in to Dunlin',
  'login.lede':
    'Use the admin account for this server. Signing in does not connect to any SSH host.',
  'login.username.label': 'Username',
  'login.username.placeholder': 'admin',
  'login.password.label': 'Password',
  'login.submit': 'Sign in',
  'login.submitting': 'Signing in…',
  'login.foot':
    'After 5 failed password attempts the admin account is locked for 15 minutes. TOTP failures count toward the IP limit instead. Both limits clear automatically.',
  'login.error.username': 'Enter your username.',
  'login.error.password': 'Enter your password.',

  'totp.title': 'Two-step verification',
  'totp.lede.totp':
    'Enter the current 6-digit code from the authenticator app you use for Dunlin.',
  'totp.lede.recovery':
    'Enter one of your 16-character recovery codes. Dashes and spaces are optional; case does not matter.',
  'totp.code.label': '6-digit code',
  'totp.code.hint': 'Codes change every 30 seconds. Each code works once.',
  'totp.code.placeholder': '000000',
  'totp.recovery.label': 'Recovery code',
  'totp.recovery.hint':
    '16 characters; dashes and spaces are optional and case does not matter. Each code works once.',
  'totp.recovery.placeholder': 'xxxx-xxxx-xxxx-xxxx',
  'totp.switchToRecovery': 'Use a recovery code instead',
  'totp.switchToTotp': 'Use an authenticator code instead',
  'totp.hint':
    'This challenge is valid for 5 minutes. Five wrong codes end it; sign in with your password again for a new one.',
  'totp.submit': 'Verify and sign in',
  'totp.submitting': 'Verifying…',
  'totp.expiresIn': 'Challenge expires in {time}.',
  'totp.signInAgain': 'Sign in again',
  'totp.wrongAccount': 'Wrong account?',
  'totp.backToSignIn': 'Back to sign in',
  'totp.error.code': 'Enter the 6-digit code from your authenticator app.',
  'totp.error.recovery': 'A recovery code is 16 letters and digits, with optional dashes or spaces.',

  'error.invalid_credentials.title': 'Invalid username or password',
  'error.invalid_credentials.text':
    'Check both fields and try again. After 5 failed password attempts, the admin account is locked for 15 minutes.',
  'error.account_locked.title': 'Admin account locked',
  'error.account_locked.text':
    'Sign-in is paused for {wait} after 5 failed password attempts. Trying again earlier does not shorten the lock; the correct password is refused until it expires.',
  'error.rate_limited.title': 'Too many attempts from this network',
  'error.rate_limited.text':
    'Dunlin blocked this IP address for {wait} after 20 failed attempts. Wait for the block to expire, then try again. Restarting Dunlin clears the block immediately.',
  'error.setup_token_required.title': 'Setup token required',
  'error.setup_token_required.text':
    'This deployment sets DUNLIN_SETUP_TOKEN. Enter the token from the server environment and try again.',
  'error.invalid_setup_token.title': 'Setup token not accepted',
  'error.invalid_setup_token.text':
    'Check the token against DUNLIN_SETUP_TOKEN on the server, then try again.',
  'error.already_initialized.title': 'Dunlin is already set up',
  'error.already_initialized.text':
    'The admin account exists. Sign in with it instead.',
  'error.invalid_code.title': 'That code was not accepted',
  'error.invalid_code.text':
    'Check that your device clock is correct and try the current code. The same challenge stays valid, and each code works only once.',
  'error.mfa_challenge_invalid.title': 'This sign-in challenge is no longer valid',
  'error.mfa_challenge_invalid.text':
    'It expired or was already used. Sign in with your password again to get a new 5-minute challenge.',
  'error.too_many_attempts.title': 'Too many incorrect codes',
  'error.too_many_attempts.text':
    'This sign-in challenge ended after 5 wrong attempts. Sign in with your password again to get a new 5-minute challenge. The admin account is not locked by TOTP failures.',
  'error.validation.title': 'Check the form',
  'error.validation.text': 'The server did not accept these values. Correct them and try again.',
  'error.csrf_failed.title': 'Your session token was not accepted',
  'error.csrf_failed.text': 'Reload the page to resume this session, then try again.',
  'error.origin_not_allowed.title': 'Request origin not allowed',
  'error.origin_not_allowed.text':
    'Open Dunlin from the address configured for this deployment, then try again.',
  'error.unauthenticated.title': 'Your session has ended',
  'error.unauthenticated.text': 'Sign in again to continue.',
  'error.network.title': 'Cannot reach the Dunlin server',
  'error.network.text':
    'Check that the server is running and this page is still open, then try again.',
  'error.internal.title': 'The server hit an unexpected error',
  'error.internal.text': 'Try again. If it keeps failing, check the Dunlin logs.',
  'error.generic.title': 'The request did not complete',
  'error.generic.text': 'Try again. If it keeps failing, reload the page.',
  'error.not_found.title': 'Not found',
  'error.not_found.text': 'The requested item does not exist or was removed.',

  'rail.label': 'Hosts',
  'rail.home': 'Dunlin home',
  'rail.heading': 'Hosts',
  'rail.loading': 'Loading hosts…',
  'rail.loadError': 'The host list could not be loaded.',
  'rail.empty.title': 'No servers yet',
  'rail.empty.text':
    'Add your first SSH server to see it here. Open Servers to add one, confirm its host key, then connect.',
  'rail.empty.action': 'Open Servers',
  'rail.ungrouped': 'Ungrouped',
  'rail.status.online': 'Online',
  'rail.status.offline': 'Offline',
  'rail.status.unknown': 'Not probed yet',
  'rail.controlNav': 'Control',
  'rail.servers': 'Servers',
  'rail.keys': 'API keys',
  'rail.audit': 'Audit log',
  'rail.quick': 'Quick connect',
  'rail.settings': 'Settings',
  'rail.account.role': 'admin',
  'rail.foot': 'Self-hosted · single admin',
  'rail.openMenu': 'Show hosts',
  'rail.closeMenu': 'Hide hosts',
  'rail.backdrop': 'Close navigation',
  'rail.latency': '{ms} ms',

  'topbar.backTo': 'Back to {host}',
  'topbar.backToHosts': 'Back to hosts',
  'topbar.views.label': 'Host views',
  'topbar.view.terminal': 'Terminal',
  'topbar.view.files': 'Files',
  'topbar.view.monitor': 'Monitor',
  'topbar.hostNotLoaded': 'Host list unavailable',

  'pages.servers.title': 'Servers',
  'pages.servers.subtitle': 'SSH hosts, groups and credentials',
  'pages.keys.title': 'API keys',
  'pages.keys.subtitle': 'Scoped access for the Agent API',
  'pages.audit.title': 'Audit log',
  'pages.audit.subtitle': 'Sign-ins, host changes, sessions and API activity',
  'pages.settings.title': 'Settings',
  'pages.settings.subtitle': 'Security, sessions and appearance',
  'pages.quick.title': 'Quick connect',
  'pages.quick.subtitle': 'One-off SSH sessions that are not saved',

  'quick.form.title': 'Quick connect',
  'quick.form.lede':
    'Open an SSH shell without saving a host. The address and credentials are used for this connection only and are never stored.',
  'quick.form.tabTitle': 'Tab name (optional)',
  'quick.form.credentialHint': 'Sent once for this connection and discarded when the dialog closes.',
  'quick.form.note':
    'Nothing on this form is saved. The running session keeps only its address, port, username and title on the server; its credentials are gone once connected.',
  'quick.action.connect': 'Connect',
  'quick.action.connecting': 'Connecting…',
  'quick.action.new': 'New connection',
  'quick.validation.title': 'Use 1–100 characters without control characters.',
  'quick.validation.password': 'Enter the SSH password.',
  'quick.validation.privateKey': 'Enter the private key.',
  'quick.empty.title': 'No quick connections',
  'quick.empty.text':
    'Connect to an SSH host without saving it. Quick sessions stay on the Dunlin server until you end them and appear in Sessions like saved-host sessions.',
  'quick.empty.note':
    'Closing the browser tab does not end the session. A service restart ends it and it cannot be restored.',

  'quick.error.auth_failed.title': 'Authentication failed',
  'quick.error.auth_failed.text':
    'The SSH server rejected the username or credentials. Check them and try again.',
  'quick.error.connection_failed.title': 'Could not reach the host',
  'quick.error.connection_failed.text':
    'Check the address, port, network, jump host or proxy, then try again.',
  'quick.error.private_key_invalid.title': 'Private key not accepted',
  'quick.error.private_key_invalid.text':
    'The private key could not be parsed or the passphrase is wrong. Correct it and try again.',
  'quick.error.private_key_passphrase_required.title': 'Private key needs a passphrase',
  'quick.error.private_key_passphrase_required.text':
    'This private key is encrypted. Enter its passphrase and try again.',
  'quick.error.credential_unreadable.title': 'Credential unavailable',
  'quick.error.credential_unreadable.text':
    'The saved credential for the jump host or proxy could not be read. Update it in Servers and try again.',
  'quick.error.credential_missing.title': 'A credential is missing',
  'quick.error.credential_missing.text':
    'Enter the password or private key for this connection, or update the jump host credential in Servers.',
  'quick.error.too_many_sessions.title': 'Too many open sessions',
  'quick.error.too_many_sessions.text':
    'Dunlin is holding as many sessions as it allows. End one in Sessions, then try again.',
  'quick.error.not_found.title': 'The jump host is gone',
  'quick.error.not_found.text':
    'The selected jump host is no longer saved. Choose another jump host or connect directly.',
  'quick.error.server_shutting_down.title': 'Dunlin is shutting down',
  'quick.error.server_shutting_down.text':
    'New sessions cannot be opened while the service is stopping. Try again after it restarts.',
  'quick.error.network_error.title': 'Cannot reach the Dunlin server',
  'quick.error.network_error.text':
    'The request did not get an answer. Check that Dunlin is running, then try again.',
  'quick.error.validation_error.title': 'The connection was rejected',
  'quick.error.validation_error.text': 'Dunlin did not accept the connection: {message}',

  'servers.list.title': 'Hosts',
  'servers.list.meta': '{hosts} hosts · {groups} groups',
  'servers.columns.host': 'Host',
  'servers.columns.address': 'Address',
  'servers.columns.user': 'User',
  'servers.columns.status': 'Status',
  'servers.columns.group': 'Group',
  'servers.columns.connection': 'Connection',
  'servers.columns.auth': 'Auth',
  'servers.columns.latency': 'Latency',
  'servers.connection.direct': 'Direct',
  'servers.connection.via': 'via {host}',
  'servers.empty.title': 'No servers yet',
  'servers.empty.text':
    'Add your first SSH host to open a terminal, browse files and collect monitoring. Credentials are stored encrypted and never sent back to this browser.',

  'settings.appearance.title': 'Appearance',
  'settings.appearance.theme.title': 'Theme',
  'settings.appearance.theme.desc':
    'Follows your operating system unless you choose a theme.',
  'settings.appearance.language.title': 'Language',
  'settings.appearance.language.desc':
    'Interface language. The choice is saved in this browser.',
  'settings.security.title': 'Security',
  'settings.account.title': 'Account',
  'settings.account.desc': '{username} · single admin',
  'settings.account.totp': 'Two-factor authentication',
  'settings.account.totpOn': 'Enabled',
  'settings.account.totpOff': 'Not enabled',
  'settings.account.signOut': 'Sign out',
  'settings.account.signingOut': 'Signing out…',
  'settings.account.signOutDesc':
    'Ends this browser session. SSH sessions held by the server keep running.',

  'host.placeholder.terminal.title': 'Terminal arrives in a later phase',
  'host.placeholder.terminal.text':
    'This is the host workspace shell. The xterm.js terminal, session tabs and WebSocket transport will be added here. Session state is already held by the Dunlin server.',
  'host.placeholder.files.title': 'Files arrive in a later phase',
  'host.placeholder.files.text':
    'SFTP browsing, previews and transfer queues will be added here.',
  'host.placeholder.monitor.title': 'Monitor arrives in a later phase',
  'host.placeholder.monitor.text':
    'The Tideline signal charts for CPU, memory and network will be added here.',
  'host.placeholder.note':
    'No placeholder data is shown, so nothing here can be mistaken for a live reading.',
  'host.auth.key': 'Key',
  'host.auth.password': 'Password',
  'host.notFound.title': 'Host not found',
  'host.notFound.subtitle': 'Not in the host list',
  'host.notFound.text':
    'Host #{id} is not in the list. It may have been removed, or the link is out of date.',

  'notfound.title': 'Page not found',
  'notfound.subtitle': 'No matching page',
  'notfound.text':
    'This address does not match any Dunlin page. Check the link, or go back to the host workspace.',

  'shell.skipToContent': 'Skip to main content',

  /* ---------- Management: shared ---------- */
  'common.cancel': 'Cancel',
  'common.close': 'Close',
  'common.closeDialog': 'Close dialog',
  'common.copyFailed': 'Copy failed. Select the value and copy it manually.',

  /* ---------- Management: errors ---------- */
  'error.invalid_current_password.title': 'Current password not accepted',
  'error.invalid_current_password.text':
    'Confirm it is the password for this account. Nothing was changed; correct it and try again.',
  'error.totp_already_enabled.title': 'Two-factor authentication is already on',
  'error.totp_already_enabled.text':
    'Turn it off first if you want to enroll a new authenticator. Enrolling again replaces the pending setup only.',
  'error.totp_not_enabled.title': 'Two-factor authentication is off',
  'error.totp_not_enabled.text': 'There is nothing to turn off. Refresh the page to see the current state.',
  'error.totp_not_setup.title': 'No pending setup',
  'error.totp_not_setup.text':
    'The setup expired or was replaced. Start the setup again and enter a fresh code.',
  'error.host_key_token_invalid.title': 'The host-key confirmation expired',
  'error.host_key_token_invalid.text':
    'Nothing was trusted. Run Test connection again to see the current fingerprint and confirm it.',
  'error.host_key_unverified.title': 'Host key not trusted yet',
  'error.host_key_unverified.text':
    'Test the connection and confirm the fingerprint before connecting.',
  'error.host_key_mismatch.title': 'Host key mismatch',
  'error.host_key_mismatch.text':
    'The server presented a different key than the pinned one. The connection is refused. Check the host out of band; if the change is expected, Forget host key in Servers and confirm the new key.',
  'error.host_in_use.title': 'Host is in use',
  'error.host_in_use.text': 'Another host uses this one as a jump host. Remove that reference first.',
  'error.group_name_taken.title': 'Group name already in use',
  'error.group_name_taken.text': 'Choose another name; group names are unique.',
  'error.api_key_name_taken.title': 'Key name already in use',
  'error.api_key_name_taken.text':
    'An active key has this name. Choose another name, or revoke the old key first.',
  'error.api_key_revoked.title': 'This key has been revoked',
  'error.api_key_revoked.text': 'Revoked keys cannot be edited. Create a new key instead.',
  'error.api_key_limit_reached.title': 'API key limit reached',
  'error.api_key_limit_reached.text':
    'A deployment holds at most 50 active keys. Revoke one you no longer need, then try again.',
  'error.credential_missing.title': 'No credential stored',
  'error.credential_missing.text': 'Add the password or private key this host needs, then test again.',
  'error.credential_unreadable.title': 'Stored credential cannot be read',
  'error.credential_unreadable.text':
    'The encryption key changed or the stored data is damaged. Save the credential again.',
  'error.private_key_invalid.title': 'Private key not accepted',
  'error.private_key_invalid.text':
    'The stored key could not be parsed or its passphrase is wrong. Replace the private key and passphrase.',
  'error.private_key_passphrase_required.title': 'Private key needs a passphrase',
  'error.private_key_passphrase_required.text':
    'The stored private key is encrypted but no passphrase is stored. Replace it with the key and passphrase.',
  'error.auth_failed.title': 'Authentication failed',
  'error.auth_failed.text':
    'The server refused the username or credential. Check the username and the stored password or key, then test again.',
  'error.connection_failed.title': 'Could not reach the host',
  'error.connection_failed.text':
    'Check the address, port, network, proxy or jump host, then test again.',

  /* ---------- Management: Servers ---------- */
  'servers.list.caption': 'Saved servers',
  'servers.add': 'Add server',
  'servers.columns.actions': 'Actions',
  'servers.status.offline': 'offline',
  'servers.row.test': 'Test {host}',
  'servers.row.edit': 'Edit {host}',
  'servers.row.delete': 'Delete {host}',
  'servers.empty.note': 'Credentials are stored encrypted and are never sent back to this browser.',
  'servers.loading': 'Loading hosts…',
  'servers.connection.proxy': 'via {type} proxy',

  'servers.form.editTitle': 'Edit server',
  'servers.form.newTitle': 'New server',
  'servers.form.newSubtitle': 'Address, authentication and connection options',
  'servers.form.name': 'Name',
  'servers.form.group': 'Group',
  'servers.form.ungrouped': 'Ungrouped',
  'servers.form.address': 'Host',
  'servers.form.port': 'Port',
  'servers.form.username': 'Username',
  'servers.form.authType': 'Authentication',
  'servers.form.password': 'Password',
  'servers.form.privateKey': 'Private key',
  'servers.form.passphrase': 'Passphrase (optional)',
  'servers.form.passphraseHint': 'Only for an encrypted private key. Leave empty for a key without a passphrase.',
  'servers.form.credentialWriteHint': 'Saving writes the new credential. Stored credentials are never shown again.',
  'servers.form.credentialWriteHintNew': 'Optional now: create the server, then add the credential here. Dunlin never shows it again.',
  'servers.form.credentialStored': 'Stored',
  'servers.form.replace': 'Replace',
  'servers.form.cancelReplace': 'Keep stored credential',
  'servers.form.removeCredential': 'Remove credential',
  'servers.form.removingCredential': 'Removing…',
  'servers.form.pinnedHostKey': 'Pinned host key',
  'servers.form.pinnedHostKeyHint':
    'Removing the pinned key does not trust the new one. Test the connection again and confirm the fingerprint; this is the recovery path after a key mismatch.',
  'servers.form.term': 'TERM',
  'servers.form.jumpHost': 'Jump host',
  'servers.form.jumpNone': 'None (direct)',
  'servers.form.jumpHint':
    'Only saved hosts can be used; up to 5 hops, no loops. A jump host and an outbound proxy are mutually exclusive.',
  'servers.form.proxy': 'Proxy',
  'servers.form.proxyNone': 'Direct',
  'servers.form.proxyHost': 'Proxy host',
  'servers.form.proxyPort': 'Proxy port',
  'servers.form.proxyUsername': 'Proxy username (optional)',
  'servers.form.proxyUsernameHint': 'Sent as the proxy username when the proxy asks for credentials.',
  'servers.form.proxyPassword': 'Proxy password',
  'servers.form.proxyPasswordHint': 'A stored proxy password exists. Enter a password to replace it.',
  'servers.form.proxyPasswordHintNew': 'Stored separately from the SSH credential and never shown again.',
  'servers.form.removeProxyCredential': 'Remove proxy password',
  'servers.form.env': 'Environment',
  'servers.form.envEmpty': 'No environment variables. Add only values that are safe to store in plain text.',
  'servers.form.envName': 'Environment variable name',
  'servers.form.envValue': 'Environment variable value',
  'servers.form.envAdd': 'Add variable',
  'servers.form.envRemove': 'Remove variable',
  'servers.form.color': 'Colour',
  'servers.form.colorNone': 'No colour',
  'servers.form.colorCustom': 'Custom colour (kept)',
  'servers.form.colorHint': 'Used as the host marker in lists; the default marker is the status dot.',
  'servers.color.seaGlass': 'Sea glass',
  'servers.color.tideBlue': 'Tide blue',
  'servers.color.buoyYellow': 'Buoy yellow',
  'servers.color.kelpGreen': 'Kelp green',
  'servers.color.signalRed': 'Signal red',
  'servers.form.icon': 'Icon',
  'servers.form.iconNone': 'No icon',
  'servers.form.iconCustom': 'Custom icon (kept)',
  'servers.form.iconHint': 'A small icon shown beside the host in the rail and lists.',
  'servers.icon.server': 'Server',
  'servers.icon.archive': 'Archive',
  'servers.icon.home': 'Home',
  'servers.icon.folder': 'Folder',
  'servers.icon.file': 'File',
  'servers.icon.chart': 'Chart',

  'servers.form.notes': 'Notes (optional)',
  'servers.form.sortOrder': 'Sort order',
  'servers.form.sortOrderHint': 'Lower values sort first within a group.',
  'servers.form.test': 'Test connection',
  'servers.form.testing': 'Testing…',
  'servers.form.save': 'Save changes',
  'servers.form.saving': 'Saving…',
  'servers.form.create': 'Create server',
  'servers.form.delete': 'Delete server',

  'servers.validation.name': 'Enter a name of 1–100 characters.',
  'servers.validation.address': 'Enter a host name or IP address without a port, path or spaces.',
  'servers.validation.port': 'Enter a port from 1 to 65535.',
  'servers.validation.username': 'Enter a username without spaces.',
  'servers.validation.term': 'TERM cannot contain spaces.',
  'servers.validation.sortOrder': 'Sort order must be a whole number.',
  'servers.validation.notes': 'Notes can be at most 4096 characters.',
  'servers.validation.envName': 'Use A–Z, a–z, 0–9 and _, starting with a letter or _.',
  'servers.validation.envValue': 'Value can be at most 1024 characters.',
  'servers.validation.envDuplicate': '“{name}” is already defined.',
  'servers.validation.proxyHost': 'Enter the proxy host name or IP address.',
  'servers.validation.proxyPort': 'Enter a proxy port from 1 to 65535.',
  'servers.validation.proxyPassword': 'Enter the proxy password, or cancel the replacement.',
  'servers.validation.credentialPassword': 'Enter the password, or cancel the replacement.',
  'servers.validation.credentialKey': 'Enter the private key, or cancel the replacement.',

  'servers.test.ok': 'Connection succeeded in {ms} ms',
  'servers.test.failed': 'Connection test failed',
  'servers.test.code.host_key_unverified': 'The host key is not trusted yet. Confirm the fingerprint before connecting.',
  'servers.test.code.host_key_mismatch': 'The host key differs from the pinned one. The connection was refused.',
  'servers.test.code.credential_missing': 'This host has no credential for the selected authentication type. Add a password or private key, save, and test again.',
  'servers.test.code.credential_unreadable': 'The stored credential cannot be decrypted. Save it again.',
  'servers.test.code.private_key_invalid': 'The stored private key cannot be parsed or its passphrase is wrong. Replace the key.',
  'servers.test.code.private_key_passphrase_required': 'The stored private key is encrypted but no passphrase is stored. Replace the key with its passphrase.',
  'servers.test.code.auth_failed': 'Authentication failed. Check the username and credential.',
  'servers.test.code.connection_failed': 'Could not reach the host. Check the address, port, network, proxy or jump host.',
  'servers.test.code.internal_error': 'The server hit an internal error while testing. Try again and check the Dunlin logs if it persists.',
  'servers.test.code.unknown': 'The connection test failed: {message}',

  'servers.delete.title': 'Delete {host}?',
  'servers.delete.text': 'The server and its stored credential are removed. The pinned host key and monitoring data handling follow the API rules.',
  'servers.delete.knownHosts': 'Deleting a server does not remove its pinned host key from known_hosts. It stays pinned by address; forget it from the host key list if you no longer trust it.',
  'servers.delete.confirm': 'Delete server',
  'servers.delete.deleting': 'Deleting…',

  'servers.groups.manage': 'Manage groups',
  'servers.groups.title': 'Host groups',
  'servers.groups.description': 'Groups order and organise the host list and the sidebar.',
  'servers.groups.newName': 'New group name',
  'servers.groups.namePlaceholder': 'e.g. Lab',
  'servers.groups.nameError': 'Enter a name of 1–64 characters.',
  'servers.groups.create': 'Create group',
  'servers.groups.creating': 'Creating…',
  'servers.groups.empty': 'No groups yet. Create one to sort hosts into sections.',
  'servers.groups.hostCount': '{count} hosts',
  'servers.groups.rename': 'Rename',
  'servers.groups.renameLabel': 'New name for {name}',
  'servers.groups.save': 'Save',
  'servers.groups.delete': 'Delete',
  'servers.groups.deleteTitle': 'Delete the group “{name}”?',
  'servers.groups.deleteText': 'Hosts in this group are not deleted; they become ungrouped.',
  'servers.groups.deleteNotice': 'The hosts stay saved and move to Ungrouped.',
  'servers.groups.deleteConfirm': 'Delete group',
  'servers.groups.deleting': 'Deleting…',

  'hostkey.address': 'Host',
  'hostkey.algorithm': 'Observed algorithm',
  'hostkey.fingerprint': 'SHA-256 fingerprint',
  'hostkey.publicKey': 'Public key',
  'hostkey.forget': 'Forget host key',
  'hostkey.forgetting': 'Forgetting…',
  'hostkey.copyFingerprint': 'Copy host fingerprint',
  'hostkey.forgotten.title': 'Pinned key removed',
  'hostkey.forgotten.text':
    'The old key is forgotten. Test the connection again to see the new key and confirm it as a first connection.',
  'hostkey.confirm.title': 'Confirm {target}’s host key',
  'hostkey.confirm.lede':
    'Dunlin has no pinned key for this address yet. Compare the fingerprint with one you trust before connecting.',
  'hostkey.confirm.trust': 'Trust key and connect',
  'hostkey.confirm.trusting': 'Trusting…',
  'hostkey.confirm.compareHint':
    'On the host, run ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub to see the same fingerprint. Compare the whole value, not just the beginning.',
  'hostkey.confirm.noCredentialsTitle': 'No credentials have been sent.',
  'hostkey.confirm.noCredentialsText':
    'Dunlin checks the host key before authentication and rejects the connection until you trust it.',
  'hostkey.confirm.expiry':
    'This confirmation is valid for 10 minutes. If it expires, run Test connection again to see the key.',
  'hostkey.mismatch.title': 'Host key mismatch for {target}',
  'hostkey.mismatch.lede':
    'The key on the server does not match the fingerprint Dunlin pinned for this address. The connection is refused.',
  'hostkey.mismatch.refused.title': 'Connection refused',
  'hostkey.mismatch.refused.text':
    'No credentials were sent. A changed host key can mean the server was reinstalled or its SSH configuration changed, but it can also mean the connection is being intercepted. There is no trust-anyway action here.',
  'hostkey.mismatch.pinned': 'Pinned record',
  'hostkey.mismatch.pinnedBadge': 'Trusted before',
  'hostkey.mismatch.observed': 'Observed now',
  'hostkey.mismatch.observedBadge': 'Not trusted',
  'hostkey.mismatch.next': 'What to do next',
  'hostkey.mismatch.next1': 'Check the new fingerprint directly on the host, out of band.',
  'hostkey.mismatch.next2':
    'Only if you expected the change, remove the pinned record with Forget host key.',
  'hostkey.mismatch.next3':
    'Test the connection again. Dunlin will treat the new key as a first connection and ask you to confirm it. Removing the old record does not trust the new key by itself.',

  /* ---------- Management: API keys ---------- */
  'keys.list.title': 'Your API keys',
  'keys.list.meta': '{count} keys · scoped for the Agent API',
  'keys.list.caption': 'API keys',
  'keys.add': 'New API key',
  'keys.loading': 'Loading API keys…',
  'keys.loadError.title': 'API keys could not be loaded',
  'keys.loadError.text': 'Check that the Dunlin server is running, then try again.',
  'keys.empty.title': 'No API keys yet',
  'keys.empty.text':
    'API keys let scripts and agents call the Agent API. Give each key only the permissions it needs; a key can be revoked at any time.',
  'keys.empty.action': 'Create API key',
  'keys.empty.note': 'The key value is shown once at creation and cannot be retrieved later.',
  'keys.columns.name': 'Name',
  'keys.columns.permissions': 'Permissions',
  'keys.columns.created': 'Created',
  'keys.columns.lastUsed': 'Last used',
  'keys.columns.status': 'Status',
  'keys.columns.actions': 'Actions',
  'keys.row.edit': 'Edit {name}',
  'keys.status.active': 'Active',
  'keys.status.revoked': 'Revoked',
  'keys.lastUsed.never': 'never',
  'keys.saved': 'Changes saved. New permissions apply to the next API call.',
  'keys.revokedNotice': 'The key was revoked. Requests with it now fail.',
  'keys.form.newTitle': 'Create API key',
  'keys.form.newSubtitle': 'Name the key and choose only the permissions it needs',
  'keys.form.editTitle': 'Edit API key',
  'keys.form.note':
    'Key values are shown once at creation and cannot be retrieved. Permission changes apply to new API calls.',
  'keys.form.revokedNote':
    'This key is revoked and cannot be edited or used again. Its name is free for a new key.',
  'keys.form.revokedAt': 'revoked {date}',
  'keys.form.lastUsedMeta': 'last used {date}',
  'keys.form.name': 'Key name',
  'keys.form.permissions': 'Permissions',
  'keys.form.revoke': 'Revoke key',
  'keys.form.create': 'Create key',
  'keys.form.creating': 'Creating…',
  'keys.form.save': 'Save changes',
  'keys.form.saving': 'Saving…',
  'keys.form.close': 'Close',
  'keys.validation.name': 'Enter a name of 1–64 characters.',
  'keys.validation.permissions': 'Choose at least one permission.',
  'keys.permission.hosts.name': 'Hosts',
  'keys.permission.hosts.desc': 'Add, edit and remove servers.',
  'keys.permission.sessions.name': 'Sessions',
  'keys.permission.sessions.desc': 'Create, list, suspend and close sessions.',
  'keys.permission.terminal_io.name': 'Terminal I/O',
  'keys.permission.terminal_io.desc': 'Send input and read live terminal output.',
  'keys.permission.commands.name': 'Commands',
  'keys.permission.commands.desc': 'Run one-shot commands and read results.',
  'keys.permission.sftp.name': 'SFTP',
  'keys.permission.sftp.desc': 'Browse, upload, download and change files.',
  'keys.permission.metrics.name': 'Metrics',
  'keys.permission.metrics.desc': 'Read host monitoring history.',
  'keys.permission.audit.name': 'Audit',
  'keys.permission.audit.desc': 'Read the audit log.',
  'keys.oneTime.title': 'Copy your new API key',
  'keys.oneTime.lede':
    'This is the only time the full key is shown. Once you close this dialog it cannot be retrieved; if you lose it, revoke the key and create a new one.',
  'keys.oneTime.keyLabel': 'API key',
  'keys.oneTime.copy': 'Copy key',
  'keys.oneTime.copied': 'Copied',
  'keys.oneTime.warning':
    'Only shown once. Dunlin stores only a hash. Do not paste it into chats, tickets or logs.',
  'keys.oneTime.done': 'I’ve saved the key',
  'keys.revoke.title': 'Revoke {name}?',
  'keys.revoke.text':
    'Requests using this key fail immediately. Revocation cannot be undone; create a new key if you need access again.',
  'keys.revoke.keep': 'Keep key',
  'keys.revoke.confirm': 'Revoke key',
  'keys.revoke.revoking': 'Revoking…',

  /* ---------- Management: Audit log ---------- */
  'audit.list.title': 'Event log',
  'audit.list.meta': '{count} events',
  'audit.list.metaEmpty': 'No events',
  'audit.list.caption': 'Audit log',
  'audit.list.order': 'Newest first',
  'audit.list.end': 'End of the log',
  'audit.loading': 'Loading audit events…',
  'audit.loadError.title': 'The audit log could not be loaded',
  'audit.loadError.text': 'Check that the Dunlin server is running, then try again.',
  'audit.loadMore': 'Load older events',
  'audit.empty.title': 'No audit events yet',
  'audit.empty.text':
    'Sign-ins, host and key changes, session activity and SFTP transfers are recorded here.',
  'audit.emptyFiltered.title': 'No audit events match these filters',
  'audit.emptyFiltered.text':
    'Nothing in this range matches the chosen action and outcome. Try a wider filter. The log records sign-ins, host and key changes, session activity and SFTP transfers.',
  'audit.filters.label': 'Filter audit log',
  'audit.filters.action': 'Filter by action',
  'audit.filters.outcome': 'Filter by outcome',
  'audit.filters.allActions': 'All actions',
  'audit.filters.allOutcomes': 'All outcomes',
  'audit.filters.clear': 'Clear filters',
  'audit.columns.time': 'Time',
  'audit.columns.event': 'Event',
  'audit.columns.actor': 'Actor',
  'audit.columns.outcome': 'Outcome',
  'audit.columns.source': 'Source',
  'audit.columns.target': 'Target',
  'audit.columns.actions': 'Actions',
  'audit.outcome.success': 'success',
  'audit.outcome.failure': 'failure',
  'audit.actor.unknown': 'Unknown',
  'audit.row.showDetail': 'Show details',
  'audit.row.hideDetail': 'Hide details',
  'audit.detail.empty': 'No extra details for this event.',
  'audit.detail.requestId': 'Request ID',
  'audit.detail.userAgent': 'User agent',
  'audit.detail.userAgentEmpty': 'Not recorded',
  'audit.detail.key.name': 'Name',
  'audit.detail.key.method': 'Method',
  'audit.detail.key.stage': 'Stage',
  'audit.detail.key.reason': 'Reason',
  'audit.detail.key.current': 'Current session',
  'audit.detail.key.sessions_revoked': 'Sessions revoked',
  'audit.detail.key.recovery_codes_generated': 'Recovery codes generated',
  'audit.detail.key.recovery_codes_remaining': 'Recovery codes remaining',
  'audit.detail.key.auth_type': 'Auth type',
  'audit.detail.key.password': 'Password',
  'audit.detail.key.private_key': 'Private key',
  'audit.detail.key.passphrase': 'Passphrase',
  'audit.detail.key.proxy_type': 'Proxy type',
  'audit.detail.key.host_key': 'Host key',
  'audit.detail.key.fingerprint_sha256': 'Fingerprint',
  'audit.detail.key.created': 'Created',
  'audit.detail.key.prefix': 'Key prefix',
  'audit.detail.key.last4': 'Key suffix',
  'audit.detail.key.permissions': 'Permissions',
  'audit.detail.key.previous_name': 'Previous name',
  'audit.detail.key.host_id': 'Host ID',
  'audit.detail.key.host_name': 'Host',
  'audit.detail.key.title': 'Title',
  'audit.detail.key.state': 'State',
  'audit.detail.key.path': 'Path',
  'audit.detail.key.to': 'To',
  'audit.detail.key.from': 'From',
  'audit.detail.key.recursive': 'Recursive',
  'audit.detail.key.paths': 'Paths',
  'audit.detail.key.path_count': 'Path count',
  'audit.detail.key.mode': 'Mode',
  'audit.detail.key.size': 'Size',
  'audit.detail.key.overwritten': 'Overwritten',
  'audit.detail.key.api_key_id': 'API key ID',
  'audit.detail.key.cols': 'Columns',
  'audit.detail.key.rows': 'Rows',
  'audit.detail.key.input_bytes': 'Input bytes',
  'audit.detail.key.resizes': 'Resizes',
  'audit.detail.key.duration_ms': 'Duration (ms)',
  'audit.detail.key.exit_code': 'Exit code',
  'audit.detail.key.timed_out': 'Timed out',
  'audit.detail.key.truncated': 'Truncated',
  'audit.detail.key.stdout_bytes': 'Stdout bytes',
  'audit.detail.key.stderr_bytes': 'Stderr bytes',
  'audit.detail.key.account_locked': 'Account locked',
  'audit.detail.key.attempts_exhausted': 'Attempts exhausted',
  'audit.action.auth.setup': 'Initial setup',
  'audit.action.auth.login': 'Sign-in',
  'audit.action.auth.logout': 'Sign-out',
  'audit.action.auth.passwordChange': 'Password changed',
  'audit.action.auth.totpSetup': 'TOTP setup started',
  'audit.action.auth.totpEnable': 'TOTP enabled',
  'audit.action.auth.totpDisable': 'TOTP disabled',
  'audit.action.sessionRevoked': 'Session revoked',
  'audit.action.hostCreated': 'Host created',
  'audit.action.hostUpdated': 'Host updated',
  'audit.action.hostDeleted': 'Host deleted',
  'audit.action.hostCredentialUpdated': 'Host credential updated',
  'audit.action.hostCredentialRemoved': 'Host credential removed',
  'audit.action.hostProxyCredentialUpdated': 'Proxy password updated',
  'audit.action.hostProxyCredentialRemoved': 'Proxy password removed',
  'audit.action.hostGroupCreated': 'Host group created',
  'audit.action.hostGroupUpdated': 'Host group updated',
  'audit.action.hostGroupDeleted': 'Host group deleted',
  'audit.action.knownHostTrusted': 'Host key trusted',
  'audit.action.knownHostRemoved': 'Host key forgotten',
  'audit.action.terminalSessionCreated': 'Terminal session created',
  'audit.action.terminalSessionRenamed': 'Terminal session renamed',
  'audit.action.terminalSessionSuspended': 'Terminal session suspended',
  'audit.action.terminalSessionResumed': 'Terminal session resumed',
  'audit.action.terminalSessionEnded': 'Terminal session ended',
  'audit.action.terminalSessionDeleted': 'Terminal session removed',
  'audit.action.sftpMkdir': 'Folder created',
  'audit.action.sftpRename': 'File renamed',
  'audit.action.sftpCopy': 'File copied',
  'audit.action.sftpMove': 'File moved',
  'audit.action.sftpDelete': 'File deleted',
  'audit.action.sftpChmod': 'Permissions changed',
  'audit.action.sftpUpload': 'File uploaded',
  'audit.action.apiKeyCreated': 'API key created',
  'audit.action.apiKeyUpdated': 'API key updated',
  'audit.action.apiKeyRevoked': 'API key revoked',
  'audit.action.agentTerminalAttached': 'Agent attached to terminal',
  'audit.action.agentTerminalDetached': 'Agent detached from terminal',
  'audit.action.agentCommandExecuted': 'Agent command executed',
  'audit.action.agentCommandFailed': 'Agent command failed',

  /* ---------- Management: Settings ---------- */
  'settings.password.title': 'Password',
  'settings.password.lastChanged': 'Last changed {date}.',
  'settings.password.change': 'Change password',
  'settings.password.current': 'Current password',
  'settings.password.new': 'New password',
  'settings.password.newHint': '12–256 characters. Spaces count and are not trimmed.',
  'settings.password.confirm': 'Confirm new password',
  'settings.password.submit': 'Change password',
  'settings.password.saving': 'Changing…',
  'settings.password.error.current': 'Enter your current password.',
  'settings.password.error.length': 'Use 12–256 characters. Spaces count toward the length.',
  'settings.password.error.confirm': 'The two new passwords do not match.',
  'settings.password.sessionsHint':
    'Changing the password signs out every other browser session. This session stays signed in.',
  'settings.password.success': 'Password changed. Other sessions were signed out.',
  'settings.password.successRevoked':
    'Password changed. {count} other sessions were signed out; this session stays signed in.',

  'settings.totp.title': 'Two-factor authentication',
  'settings.totp.enabledDesc': 'TOTP enabled. You enter a 6-digit code each time you sign in.',
  'settings.totp.disabledDesc':
    'Not enabled. Turning it on adds a 6-digit code from an authenticator app to each sign-in.',
  'settings.totp.enabledNote':
    'If you lose the authenticator, use a recovery code, or turn two-factor off with your password and a current code. Recovery codes are shown once when enabled and stored only as hashes.',
  'settings.totp.enable': 'Turn on two-factor',
  'settings.totp.disable': 'Turn off',
  'settings.totp.enableForm.password': 'Current password',
  'settings.totp.enableForm.passwordHint': 'Confirms this change is yours. Your password is not changed.',
  'settings.totp.enableForm.code': '6-digit code from your app',
  'settings.totp.enableForm.codeHint': 'Enter the current code. It changes every 30 seconds and each code works once.',
  'settings.totp.enableForm.submit': 'Turn on two-factor verification',
  'settings.totp.enableForm.submitting': 'Verifying…',
  'settings.totp.disableTitle': 'Turn off two-factor authentication?',
  'settings.totp.disableText':
    'After this, signing in only asks for your password. Confirm with your password and a current TOTP code or a recovery code.',
  'settings.totp.disableForm.password': 'Current password',
  'settings.totp.disableForm.code': 'Current code or recovery code',
  'settings.totp.disableForm.codeHint': 'A 6-digit authenticator code, or one of the 16-character recovery codes.',
  'settings.totp.disable.codeRequired': 'Enter a current 6-digit code or a recovery code.',
  'settings.totp.disableConfirm': 'Turn off two-factor',
  'settings.totp.disabling': 'Turning off…',
  'settings.totp.enabledNotice': 'Two-factor authentication is on. Keep your recovery codes somewhere safe.',
  'settings.totp.disabledNotice': 'Two-factor authentication is off. Signing in now only asks for your password.',
  'settings.totp.codeInvalid.title': 'That code was not accepted',
  'settings.totp.codeInvalid.text': 'Check that your device clock is correct and try the current code. Nothing was changed; you can try again.',
  'settings.totp.setup.lede':
    'Scan the QR code with an authenticator app, then confirm a code. You will enter a code each time you sign in.',
  'settings.totp.setup.currentPassword': 'Current password',
  'settings.totp.setup.currentPasswordHint': 'Required to start a new enrollment. Your password is not changed.',
  'settings.totp.setup.warning':
    'Starting the setup creates a new pending secret. Do not close this page until two-factor is on; the secret is shown only this once.',
  'settings.totp.setup.start': 'Show setup key',
  'settings.totp.setup.starting': 'Preparing…',
  'settings.totp.setup.passwordRequired.title': 'Password required',
  'settings.totp.setup.passwordRequired.text': 'Enter your current password to continue.',
  'settings.totp.setup.qrAlt': 'QR code for adding {issuer} account {account} to an authenticator app',
  'settings.totp.setup.qrCaption': 'Scan with any TOTP authenticator. {issuer} · {account}',
  'settings.totp.setup.qrUnavailable': 'The QR code could not be drawn here. Enter the setup key manually.',
  'settings.totp.setup.setupKey': 'Setup key',
  'settings.totp.setup.uri': 'otpauth URI',
  'settings.totp.setup.manualHint':
    'Can’t scan? Enter the setup key manually: time-based, 6 digits, 30-second period. The key is shown during setup only; after you enable two-factor Dunlin stores the secret encrypted.',
  'settings.totp.setup.oneTimeHint':
    'This page shows the key once. After you enable two-factor, reloading or closing the page discards it; start the setup again for a new key.',
  'settings.totp.copyKey': 'Copy setup key',
  'settings.totp.copyUri': 'Copy otpauth URI',
  'settings.totp.copied': 'Copied',

  'settings.recovery.title': 'Save your recovery codes',
  'settings.recovery.lede':
    'These 10 one-time codes are the way back in if you lose your authenticator. They are shown once; Dunlin stores only their hashes.',
  'settings.recovery.listLabel': 'Recovery codes',
  'settings.recovery.copyAll': 'Copy all',
  'settings.recovery.download': 'Download .txt',
  'settings.recovery.warning':
    'Shown once. Closing this dialog discards them. If you lose them, turn two-factor off and on again from Settings to create a new set.',
  'settings.recovery.foot':
    'Each code signs in once. A recovery code works in the same field as an authenticator code on the two-step verification screen.',
  'settings.recovery.confirm': 'I’ve saved these codes — continue',

  'settings.sessions.title': 'Active sessions',
  'settings.sessions.desc':
    'Revoke a session if you do not recognize it. The current session signs out from the account panel.',
  'settings.sessions.refresh': 'Refresh',
  'settings.sessions.loading': 'Loading active sessions…',
  'settings.sessions.empty': 'No active sessions.',
  'settings.sessions.thisDevice': 'This device',
  'settings.sessions.unknownDevice': 'Unknown browser',
  'settings.sessions.created': 'created {date}',
  'settings.sessions.lastSeen': 'last seen {date}',
  'settings.sessions.expires': 'expires {date}',
  'settings.sessions.currentNote': 'Current browser',
  'settings.sessions.revoke': 'Revoke',
  'settings.sessions.revokeAria': 'Revoke session {device}',
  'settings.sessions.revokeTitle': 'Revoke this session?',
  'settings.sessions.revokeText':
    'The browser signed in there is signed out immediately. Any SSH sessions held by Dunlin keep running.',
  'settings.sessions.revokeDevice': '{device} · {ip}',
  'settings.sessions.revokeConfirm': 'Revoke session',
  'settings.sessions.revoking': 'Revoking…',
  'settings.sessions.revokedNotice': 'The session was revoked.',

  'settings.account.role': 'Role',
  'settings.account.roleDesc': 'Single admin — no other accounts exist on this server.',
  'settings.account.passwordChanged': 'Password changed',
  'settings.account.passwordChangedDesc': 'Last changed {date}.',

  // Terminal workspace (merged; appended)
    'common.save': 'Save',

  'terminal.tabs.label': 'Terminal sessions',

  'terminal.action.new': 'New session',

  'terminal.action.sessions': 'Sessions',

  'terminal.action.creating': 'Opening a session…',

  'terminal.tab.close': 'Close {title}',

  'terminal.tab.unread': 'New output',

  'terminal.state.running': 'Running',

  'terminal.state.suspended': 'Suspended',

  'terminal.state.ended': 'Ended',

  'terminal.state.attached': 'Attached',

  'terminal.tab.connecting': 'Connecting',

  'terminal.loading': 'Loading sessions…',

  'terminal.loadError.title': 'Cannot load sessions',

  'terminal.loadError.text':
    'The session list could not be loaded. SSH sessions on the server are not affected by a failed page load.',

  'terminal.empty.title': 'No open sessions on {host}',

  'terminal.empty.text':
    'Sessions are held by the Dunlin server, not by this browser. Start a shell to work on {host}; it stays open until you end it.',

  'terminal.empty.note': 'A Dunlin service restart ends SSH sessions; they are not restored afterwards.',

  'terminal.empty.endedNote': 'Ended session records stay in Sessions until you remove them.',

  'terminal.empty.openSessions': 'Open Sessions',

  'terminal.connecting': 'Connecting to {host}…',

  'terminal.reconnect.title': 'Connection lost — reconnecting to {host}',

  'terminal.reconnect.detail':
    'The SSH session is still running on the server. The terminal continues with its scrollback when the connection returns.',

  'terminal.reconnect.attempts': 'attempt {attempt} · next retry in {seconds}s',

  'terminal.reconnect.retrying': 'attempt {attempt} · retrying now',

  'terminal.reconnect.cause.heartbeat': 'The connection missed a heartbeat.',

  'terminal.reconnect.cause.slow_consumer': 'The terminal fell behind the server output.',

  'terminal.reconnect.cause.network': 'The network connection dropped.',

  'terminal.reconnect.manual': 'Retry now',

  'terminal.suspended.title': 'Session suspended',

  'terminal.suspended.detail': 'The SSH session is still running on the server. Restore it to continue.',

  'terminal.suspended.restore': 'Restore',

  'terminal.replaced.title': 'Taken over by another connection',

  'terminal.replaced.detail':
    'Another Dunlin page attached to this session. The shell was not ended; reattach here to take it back.',

  'terminal.replaced.reattach': 'Reattach',

  'terminal.ended.title': 'Session ended',

  'terminal.ended.reason.user_requested': 'The SSH session was ended on request.',

  'terminal.ended.reason.shell_exited': 'The remote shell exited.',

  'terminal.ended.reason.connection_lost': 'The SSH connection was lost.',

  'terminal.ended.reason.server_shutdown':
    'Dunlin shut down. SSH sessions are not restored after a restart.',

  'terminal.ended.reason.server_restart':
    'Dunlin restarted. SSH sessions are not restored after a restart.',

  'terminal.ended.reason.unknown': 'The SSH session ended.',

  'terminal.ended.new': 'New session',

  'terminal.ended.openSessions': 'Open Sessions',

  'terminal.ended.closeTab': 'Close tab',

  'terminal.error.title': 'Terminal connection stopped',

  'terminal.error.protocol_error': 'The terminal connection hit a protocol error and was stopped.',

  'terminal.error.session_gone':
    'This session no longer exists. It may have been removed or ended elsewhere.',

  'terminal.error.connection_failed': 'The terminal connection could not be opened.',

  'terminal.error.unauthenticated': 'Your Dunlin sign-in has expired. Sign in again to reconnect.',

  'terminal.error.reconnect': 'Reconnect',

  'terminal.error.remove': 'Close tab',

  'terminal.rejoin.title': 'Session rejoined',

  'terminal.rejoin.away': 'browser away {duration} · scrollback restored',

  'terminal.rejoin.restored': 'scrollback restored',

  'terminal.rejoin.truncated': 'earlier output trimmed',

  'terminal.rejoin.awayTruncated': 'browser away {duration} · scrollback restored, earlier output trimmed',

  'terminal.rejoin.restoredTruncated': 'scrollback restored, earlier output trimmed',

  'terminal.rejoin.at': 'Rejoined at {time}',

  'terminal.search.label': 'Find in terminal',

  'terminal.search.placeholder': 'Find in terminal',

  'terminal.search.next': 'Next match',

  'terminal.search.previous': 'Previous match',

  'terminal.search.close': 'Close search',

  'terminal.search.noResults': 'No results',

  'terminal.search.count': '{index} of {count}',

  'terminal.search.countOnly': '{count} matches',

  'terminal.search.many': 'More than {count} matches',

  'terminal.search.hint': 'Search runs over the terminal scrollback on this page.',

  'terminal.clipboard.copied': 'Selection copied.',

  'terminal.clipboard.empty': 'Nothing is selected.',

  'terminal.clipboard.copyFailed': 'Clipboard access was denied by the browser.',

  'terminal.clipboard.pasteFailed': 'Clipboard access was denied by the browser.',

  'terminal.clipboard.pasteUnavailable':
    'This browser does not allow reading the clipboard here. Use the context menu or the native paste shortcut.',

  'terminal.keys.label': 'Terminal keys',

  'terminal.keys.esc': 'Esc',

  'terminal.keys.ctrl': 'Ctrl',

  'terminal.keys.tab': 'Tab',

  'terminal.keys.up': 'Up arrow',

  'terminal.keys.down': 'Down arrow',

  'terminal.keys.left': 'Left arrow',

  'terminal.keys.right': 'Right arrow',

  'terminal.keys.home': 'Home',

  'terminal.keys.end': 'End',

  'terminal.keys.ctrlArmed': 'Ctrl is armed. The next typed key is sent as a control character.',

  'terminal.shortcuts.title': 'Keyboard shortcuts',

  'terminal.shortcuts.open': 'Keyboard shortcuts',

  'terminal.shortcuts.group.terminal': 'Terminal',

  'terminal.shortcuts.group.sessions': 'Sessions',

  'terminal.shortcuts.copy': 'Copy selection',

  'terminal.shortcuts.paste': 'Paste',

  'terminal.shortcuts.search': 'Search the scrollback',

  'terminal.shortcuts.new': 'New session',

  'terminal.shortcuts.close': 'Close active tab',

  'terminal.shortcuts.prev': 'Previous tab',

  'terminal.shortcuts.next': 'Next tab',
  'terminal.shortcuts.moveLeft': 'Move tab left',
  'terminal.shortcuts.moveRight': 'Move tab right',
  'terminal.shortcuts.rename': 'Rename tab',
  'terminal.shortcuts.menu': 'Tab actions menu',

  'terminal.shortcuts.help': 'This shortcut list',

  'terminal.shortcuts.note':
    'These shortcuts are handled by this page before the remote shell sees them while the terminal has focus.',

  'terminal.drawer.title': 'Sessions',

  'terminal.drawer.close': 'Close sessions',

  'terminal.drawer.sub': '{host} · {user}@{address}',

  'terminal.drawer.note':
    'Sessions stay on the server until you end or remove them. Dunlin never cleans them up automatically.',

  'terminal.drawer.footNote':
    'A Dunlin service restart ends SSH sessions; they are not restored afterwards. Nothing is cleaned up automatically.',

  'terminal.drawer.empty': 'No sessions yet. Start one from the terminal.',

  'terminal.drawer.hostRemoved': 'host removed',

  'terminal.drawer.meta.running': 'running since {since} · last activity {last}',

  'terminal.drawer.meta.suspended': 'last activity {last} · SSH connection held',

  'terminal.drawer.meta.ended': 'ended {ended} · {reason}',

  'terminal.drawer.reason.user_requested': 'ended on request',

  'terminal.drawer.reason.shell_exited': 'shell exited',

  'terminal.drawer.reason.connection_lost': 'connection lost',

  'terminal.drawer.reason.server_shutdown': 'server shutdown',

  'terminal.drawer.reason.server_restart': 'server restart',

  'terminal.drawer.reason.unknown': 'reason not recorded',

  'terminal.drawer.action.rename': 'Rename',

  'terminal.drawer.action.save': 'Save',

  'terminal.drawer.action.cancel': 'Cancel',

  'terminal.drawer.action.suspend': 'Suspend',

  'terminal.drawer.action.restore': 'Restore',

  'terminal.drawer.action.end': 'End',

  'terminal.drawer.action.remove': 'Remove',

  'terminal.drawer.renameLabel': 'Session name',

  'terminal.drawer.renameError': 'Use 1–100 characters. Control characters are not allowed.',

  'terminal.drawer.clearEnded': 'Clear ended ({count})',

  'terminal.drawer.clearEndedEmpty': 'Clear ended',

  'terminal.drawer.busy': 'Updating…',

  'terminal.drawer.actionFailed': 'Could not update the session: {message}',

  'terminal.drawer.unsavedRename': 'Saving the previous rename failed. Resolve it before editing another.',

  'terminal.drawer.loadError': 'The session list could not be refreshed. Showing the last known records.',

  'terminal.close.title': 'Close the {title} tab?',

  'terminal.close.text':
    'Choose what happens to the SSH session behind this tab. The default keeps it on the server so you can rejoin later.',

  'terminal.close.legend': 'What to do with the SSH session',

  'terminal.close.suspend': 'Suspend the session',

  'terminal.close.suspend.default': 'Default',

  'terminal.close.suspend.desc':
    'Keep the SSH connection and terminal state on the server. Rejoin from Sessions at any time.',

  'terminal.close.end': 'End the SSH session',

  'terminal.close.end.desc':
    'Close the shell and release the connection. The scrollback for this session is discarded.',

  'terminal.close.note':
    'Closing this browser tab alone does not end a session; the session is kept on the server. A Dunlin service restart ends sessions and they are not restored.',

  'terminal.close.confirm': 'Close tab',

  'terminal.close.confirming': 'Closing…',

  'terminal.close.failed': 'The session could not be closed: {message}',

  'terminal.create.host_key_unverified.title': 'Confirm the host key first',

  'terminal.create.host_key_unverified.text':
    "Dunlin has not seen this host's key yet. Test the connection in Servers and trust the key, then open a session.",

  'terminal.create.host_key_mismatch.title': 'Host key changed',

  'terminal.create.host_key_mismatch.text':
    'Dunlin refused the connection because the host presented a different key. Verify the host in Servers; a changed key is never trusted automatically.',

  'terminal.create.credential_missing.title': 'No credentials stored',

  'terminal.create.credential_missing.text':
    'Add a password or private key for this host in Servers, then try again.',

  'terminal.create.credential_unreadable.title': 'Stored credentials cannot be read',

  'terminal.create.credential_unreadable.text':
    'Dunlin could not decrypt the stored credentials. Re-enter them for this host in Servers.',

  'terminal.create.private_key_invalid.title': 'The private key was rejected',

  'terminal.create.private_key_invalid.text':
    'The stored private key is not usable. Replace it for this host in Servers.',

  'terminal.create.private_key_passphrase_required.title': 'The private key needs a passphrase',

  'terminal.create.private_key_passphrase_required.text':
    'Store the key passphrase for this host in Servers, then try again.',

  'terminal.create.auth_failed.title': 'The SSH server rejected the credentials',

  'terminal.create.auth_failed.text':
    'Check the username and the password or key for this host in Servers, then try again.',

  'terminal.create.connection_failed.title': '{host} could not be reached',

  'terminal.create.connection_failed.text':
    'The SSH connection failed. Check the address, port, network or jump path, then try again.',

  'terminal.create.too_many_sessions.title': 'Too many open sessions',

  'terminal.create.too_many_sessions.text':
    'Dunlin is holding as many sessions as it allows. End a session in Sessions, then try again.',

  'terminal.create.not_found.title': 'This host is no longer saved',

  'terminal.create.not_found.text':
    'It was removed from Servers. Add the host again to open a terminal.',

  'terminal.create.server_shutting_down.title': 'Dunlin is shutting down',

  'terminal.create.server_shutting_down.text':
    'New sessions cannot be opened while the service is stopping. Try again after it restarts.',

  'terminal.create.network_error.title': 'Cannot reach the Dunlin server',

  'terminal.create.network_error.text':
    'The request did not get an answer. Check that Dunlin is running, then try again.',

  'terminal.create.validation_error.title': 'The session request was rejected',

  'terminal.create.validation_error.text': 'Dunlin did not accept the request: {message}',

  'terminal.create.failed.title': 'Could not open a session',

  'terminal.create.failed.text': 'Dunlin did not open the session: {message}',

  'terminal.create.servers': 'Open Servers',

  'terminal.create.retry': 'Try again',
  'files.loading': 'Loading folder…',
  'files.crumbs.label': 'Current path',
  'files.refresh': 'Refresh folder',
  'files.empty.title': 'This folder is empty',
  'files.empty.text':
    'Nothing is stored in {path} yet. Upload files or create a folder to get started.',
  'files.truncated':
    'Showing the first {count} entries of this folder. Enter a subfolder or use a shell on the host to see the rest.',
  'files.columns.label': 'Files in {path} on {host}',
  'files.columns.name': 'Name',
  'files.columns.size': 'Size',
  'files.columns.modified': 'Modified',
  'files.columns.actions': 'Actions',
  'files.selectAll': 'Select all items in this folder',
  'files.selectRow': 'Select {name}',
  'files.selected': '{count} selected',
  'files.selection.clear': 'Clear selection',
  'files.toolbar.upload': 'Upload files',
  'files.toolbar.uploadFolder': 'Upload folder',
  'files.toolbar.newFolder': 'New folder',
  'files.toolbar.zip': 'Download as zip',
  'files.toolbar.home': 'Home folder',
  'files.drop.title': 'Drop to upload to {path}',
  'files.sort.asc': 'ascending',
  'files.sort.desc': 'descending',
  'files.sort.toggle': 'Sort by {column}, {direction}',
  'files.row.actions': 'Actions for {name}',
  'files.kind.file': 'File',
  'files.kind.directory': 'Folder',
  'files.kind.symlink': 'Symbolic link',
  'files.kind.other': 'Other',

  'files.side.label': 'File details and transfers',
  'files.side.tabs': 'Files side panel',
  'files.side.details': 'Details',
  'files.side.transfers': 'Transfers',
  'files.detail.empty.title': 'Nothing selected',
  'files.detail.empty.text':
    'Select a file or folder to see its path, size, modified time and permissions.',
  'files.detail.kindSelected': '{kind} · selected',
  'files.detail.location': 'Location',
  'files.detail.path': 'Path',
  'files.detail.size': 'Size',
  'files.detail.modified': 'Modified',
  'files.detail.permissions': 'Permissions',
  'files.detail.linkTarget': 'Link target',
  'files.detail.note':
    'Preview opens read-only. Selecting a folder shows its details; Preview and Download apply to files only.',
  'files.detail.multi.title': '{count} items selected',
  'files.detail.multi.copy':
    'A multi-file download is streamed as one zip and cannot be resumed.',
  'files.detail.multi.note':
    'Folders are included recursively. If the zip is interrupted, start it again from the beginning.',
  'files.detail.multi.download': 'Download selection',
  'files.detail.mixedFolders': 'Includes folders (zipped recursively)',

  'files.action.preview': 'Preview',
  'files.action.download': 'Download',
  'files.action.rename': 'Rename',
  'files.action.delete': 'Delete',
  'files.action.copy': 'Copy to…',
  'files.action.move': 'Move to…',
  'files.action.chmod': 'Permissions',
  'files.action.working': 'Working…',
  'files.action.saving': 'Saving…',

  'files.dialog.mkdir.title': 'New folder',
  'files.dialog.mkdir.label': 'Folder name',
  'files.dialog.mkdir.hint': 'Created inside {path}.',
  'files.dialog.mkdir.confirm': 'Create folder',
  'files.dialog.rename.title': 'Rename {name}',
  'files.dialog.rename.label': 'New name',
  'files.dialog.rename.hint': 'Renamed in place. The folder stays {path}.',
  'files.dialog.rename.confirm': 'Rename',
  'files.dialog.copy.title': 'Copy {name} to…',
  'files.dialog.move.title': 'Move {name} to…',
  'files.dialog.copy.label': 'Destination path',
  'files.dialog.copy.hint': 'Full remote path, including the new name.',
  'files.dialog.copy.recursive': 'Copy folder contents recursively',
  'files.dialog.copy.recursiveHint':
    'A folder requires recursive copy. The server rejects a non-recursive folder copy with recursive_required.',
  'files.dialog.move.hint':
    'Moving uses the SFTP rename on the target. A move across filesystems fails; copy and delete instead.',
  'files.dialog.copy.confirm': 'Copy',
  'files.dialog.move.confirm': 'Move',
  'files.dialog.delete.title': 'Delete {name}?',
  'files.dialog.delete.titleMany': 'Delete {count} items?',
  'files.dialog.delete.text': 'Deleted files and folders cannot be recovered from Dunlin.',
  'files.dialog.delete.recursive':
    'Folder contents are deleted recursively. This cannot be undone.',
  'files.dialog.delete.confirm': 'Delete',
  'files.dialog.delete.deleting': 'Deleting…',
  'files.dialog.chmod.title': 'Permissions for {name}',
  'files.dialog.chmod.label': 'Octal mode',
  'files.dialog.chmod.hint':
    '3–4 octal digits from 0000 to 0777. Setuid, setgid and sticky bits are not supported.',
  'files.dialog.chmod.current': 'Current mode: {mode}',
  'files.dialog.chmod.confirm': 'Change permissions',
  'files.dialog.cancel': 'Cancel',
  'files.dialog.close': 'Close',

  'files.validate.name.empty': 'Enter a name.',
  'files.validate.name.separator': 'A name cannot contain / or \\ characters.',
  'files.validate.name.tooLong': 'The name is longer than 255 bytes.',
  'files.validate.mode': 'Use 3–4 octal digits between 0000 and 0777.',
  'files.validate.path.empty': 'Enter a destination path.',
  'files.validate.path.absolute': 'Enter an absolute remote path starting with /.',
  'files.validate.path.trailing': 'The destination cannot end with /.',
  'files.validate.path.same': 'The destination is the same as the source.',
  'files.validate.path.inside': 'The destination is inside the source folder.',

  'files.hostkey.unverified.title': 'Confirm the host key in Servers first',
  'files.hostkey.unverified.text':
    'SFTP needs a trusted host key. Open the host in Servers, run Test connection and confirm the fingerprint. No credentials are sent before the key is trusted.',
  'files.hostkey.mismatch.title': 'Host key changed — connection refused',
  'files.hostkey.mismatch.text':
    'The server presented a different key than the pinned one, so Dunlin refused the SFTP connection. Check the host out of band. If the change is expected, open the host in Servers and choose Forget host key, then test the connection again.',
  'files.hostkey.openServers': 'Open Servers',

  'files.transfers.title': 'Transfers',
  'files.transfers.empty':
    'No transfers yet. Uploads, single-file downloads and zip downloads appear here with progress and controls.',
  'files.transfers.clearCompleted': 'Clear completed',
  'files.transfers.note':
    'The queue is not saved. Leaving Files or refreshing aborts active transfers; the server keeps no transfer state.',
  'files.transfers.count.active': '{count} active',
  'files.transfers.count.queued': '{count} queued',
  'files.transfers.count.paused': '{count} paused',
  'files.transfers.count.failed': '{count} failed',
  'files.transfers.count.interrupted': '{count} interrupted',
  'files.transfers.count.done': '{count} done',
  'files.transfers.badge.queued': 'Queued',
  'files.transfers.badge.uploading': 'Uploading',
  'files.transfers.badge.downloading': 'Downloading',
  'files.transfers.badge.paused': 'Paused',
  'files.transfers.badge.failed': 'Failed',
  'files.transfers.badge.interrupted': 'Interrupted',
  'files.transfers.badge.done': 'Done',
  'files.transfers.to': 'to {path}',
  'files.transfers.toComputer': 'to this computer',
  'files.transfers.percent': '{percent}%',
  'files.transfers.fraction': '{done} of {total}',
  'files.transfers.unknownTotal': '{done} received',
  'files.transfers.pause': 'Pause',
  'files.transfers.resume': 'Resume',
  'files.transfers.cancel': 'Cancel',
  'files.transfers.remove': 'Remove',
  'files.transfers.startAgain': 'Start again',
  'files.transfers.overwriteRetry': 'Overwrite and retry',
  'files.transfers.skip': 'Skip',
  'files.transfers.openFolder': 'Open folder',
  'files.transfers.aria.progress': 'Transfer progress for {name}',
  'files.transfers.waiting': 'The host asked to wait; retrying in {seconds}s.',
  'files.transfers.note.resume':
    'Single-file downloads keep the bytes received so far. Resume continues from {offset}.',
  'files.transfers.note.zip':
    'Multi-file downloads are streamed as one zip and cannot be resumed. Start again to re-download all files.',
  'files.transfers.note.uploadRestart':
    'Uploads restart from the beginning when retried; the SFTP API has no resumable upload.',
  'files.transfers.note.fallback':
    'Handed to the browser’s own downloader because the file is too large to buffer in memory or streaming is unavailable. Progress, pause and resume are not available on this path.',
  'files.transfers.note.rangeReset':
    'The file changed on the server, so the download restarted from the beginning.',
  'files.transfers.note.rangeExpired':
    'The saved position no longer matched the file, so the download restarted from the beginning.',
  'files.transfers.note.canceled': 'Canceled. Bytes received so far were discarded.',
  'files.transfers.hostChanged':
    'The host changed. Transfers for the previous host were stopped and removed.',

  'files.preview.title': 'Preview {name}',
  'files.preview.loading': 'Loading preview…',
  'files.preview.download': 'Download file',
  'files.preview.textLabel': 'File contents',
  'files.preview.imageAlt': 'Preview of {name}',
  'files.preview.pdfLabel': 'PDF preview of {name}',
  'files.preview.pdfNote':
    'The PDF is served with a sandboxed policy: it cannot run scripts or load external resources.',
  'files.preview.htmlNote':
    'HTML and SVG files are shown as plain text and are never rendered or executed.',
  'files.preview.truncated':
    'Preview truncated at the server’s preview limit. Download the file to see all of it.',
  'files.preview.kind.text': 'Text',
  'files.preview.kind.image': 'Image',
  'files.preview.kind.pdf': 'PDF',
  'files.preview.kind.binary': 'Binary',
  'files.preview.unavailable': 'This file cannot be previewed here.',
  'files.preview.reason.too_large': 'The file is larger than the preview limit.',
  'files.preview.reason.binary': 'This is a binary file, not text or a supported image.',
  'files.preview.reason.not_text':
    'The file has a text extension but does not contain valid UTF-8 text.',
  'files.preview.reason.unknown': 'This file type is not previewable.',
  'files.preview.binaryHint':
    'Supported previews: UTF-8 text in many source/log formats, PNG, JPEG, GIF, WebP, BMP, ICO, AVIF and PDF. HTML and SVG are shown as text.',

  /* SFTP error codes (API.md §3) */
  'error.permission_denied.title': 'Permission denied',
  'error.permission_denied.text':
    'The SFTP server refused this operation for the account. Try a folder you can write to, or ask the host administrator to grant access.',
  'error.no_such_file.title': 'Not found on the host',
  'error.no_such_file.text':
    'The path no longer exists. Refresh the folder and try again.',
  'error.file_exists.title': 'That name is already in use',
  'error.file_exists.text':
    'Choose a different name, or overwrite the existing file if the action offers it.',
  'error.is_directory.title': 'That path is a folder',
  'error.is_directory.text':
    'This action applies to files. Open the folder, or use the zip download for a folder.',
  'error.not_directory.title': 'That path is not a folder',
  'error.not_directory.text': 'This action needs a directory. Go back and choose a folder.',
  'error.directory_not_empty.title': 'The folder is not empty',
  'error.directory_not_empty.text':
    'Delete its contents first, or delete the folder with recursive deletion.',
  'error.recursive_required.title': 'Recursive deletion is required',
  'error.recursive_required.text':
    'The path is a folder. Confirm recursive deletion to remove it and its contents.',
  'error.path_not_allowed.title': 'That path is not allowed',
  'error.path_not_allowed.text':
    'The server refuses this path for the operation, for example the root directory or a name that is not a single component.',
  'error.file_too_large.title': 'The file is too large',
  'error.file_too_large.text':
    'The file exceeds the server’s configured SFTP limit. Raise the limit in the Dunlin environment or transfer a smaller file.',
  'error.too_many_files.title': 'Too many files for one zip',
  'error.too_many_files.text':
    'Select fewer files, or download them in smaller groups. The server’s zip entry limit was reached.',
  'error.not_previewable.title': 'This file cannot be previewed',
  'error.not_previewable.text':
    'The file is not text, a supported image or a PDF. Download it instead.',
  'error.not_supported.title': 'The server does not support this operation',
  'error.not_supported.text':
    'For an overwriting upload this means the SFTP server lacks atomic rename support. Download the file, delete it and upload again, or use a different path.',
  'error.too_many_sftp_requests.title': 'The host is busy with other SFTP requests',
  'error.too_many_sftp_requests.text':
    'Dunlin is already using the allowed number of concurrent SFTP connections. Wait {wait} and retry, or let other transfers finish.',
  'error.sftp_timeout.title': 'The SFTP request timed out',
  'error.sftp_timeout.text':
    'The host did not finish the request in time. Check the connection, then retry.',
  'error.remote_failure.title': 'The remote SFTP server refused the operation',
  'error.remote_failure.text':
    'The operation did not complete on the host. Try again; if it keeps failing, check the host’s SFTP server.',
  'error.remote_io_error.title': 'The remote SFTP server failed',
  'error.remote_io_error.text':
    'The host reported an I/O error. Try again; if it keeps failing, check the host’s SFTP server.',
  'error.invalid_range.title': 'The saved download position is no longer valid',
  'error.invalid_range.text':
    'The file changed on the server since the partial download. The download will restart from the beginning.',

  // Monitor (merged; appended)
    'monitor.title': 'Host signals',

  'monitor.loading': 'Loading monitoring data…',

  'monitor.refresh': 'Refresh',

  'monitor.refreshing': 'Refreshing…',

  'monitor.openServers': 'Open Servers',

  'monitor.range.label': 'Time range',

  'monitor.range.1h': 'Last 60 minutes',

  'monitor.range.24h': 'Last 24 hours',

  'monitor.range.7d': 'Last 7 days',

  'monitor.meta.sampled': 'Sampled every 60s',

  'monitor.meta.sampledTitle': 'Default collection interval. DUNLIN_MONITORING_INTERVAL can change it.',

  'monitor.meta.retention': 'default retention 1 year',

  'monitor.meta.retentionTitle':
    'Default retention for samples and Top processes. DUNLIN_MONITORING_RETENTION can change it.',

  'monitor.meta.bucket': 'aggregated to {bucket}',

  'monitor.meta.samplePerBucket': '1 sample per bucket',

  'monitor.meta.updated': 'updated {time}',

  'monitor.signals.label': 'Host signal history',

  'monitor.signal.cpu': 'CPU',

  'monitor.signal.cpuUnit': 'usage %',

  'monitor.signal.memory': 'Memory',

  'monitor.signal.memoryUnit': 'used',

  'monitor.signal.network': 'Network',

  'monitor.signal.networkUnit': 'inbound',

  'monitor.note.peak': 'peak {peak}',

  'monitor.note.ofTotal': 'of {total}',

  'monitor.note.out': 'out {value}',

  'monitor.note.lastInRange': 'last in range',

  'monitor.chart.aria': '{signal} over the {range}: current {current}, peak {peak}',

  'monitor.chart.ariaEmpty': '{signal} over the {range}: no samples',

  'monitor.chart.loading': 'Loading…',

  'monitor.chart.noData': 'No data in range',

  'monitor.signal.emptyTitle': 'No samples in this range',

  'monitor.signal.emptyText':
    'Collection is running, but this host has no stored samples inside the selected time range. Try a wider range.',

  'monitor.signal.emptyTitleDisabled': 'Collection is off — no samples stored',

  'monitor.signal.emptyTextDisabled':
    'DUNLIN_MONITORING_ENABLED is false, so nothing has been collected for this host. Turn collection on and restart Dunlin to fill this view.',

  'monitor.signal.emptyTitlePending': 'Waiting for the first collection',

  'monitor.signal.emptyTextPending':
    'Dunlin samples this host every 60 seconds by default. The first chart appears after the first successful collection.',

  'monitor.process.title': 'Top processes',

  'monitor.process.meta': 'by CPU',

  'monitor.process.rowAria': '{name} (pid {pid}): {cpu} CPU, {rss} RSS',

  'monitor.process.noSample.title': 'No sample yet',

  'monitor.process.noSample.text': 'Top processes are stored with each sample. They appear after the first collection.',

  'monitor.process.empty.title': 'No process snapshot in this sample',

  'monitor.process.empty.text': 'Top processes are turned off (DUNLIN_MONITORING_TOP_N=0) or none were readable at collection time.',

  'monitor.now.title': 'Now',

  'monitor.now.empty.title': 'No readings yet',

  'monitor.now.empty.text': 'Values from the latest successful sample appear here. Nothing is shown until that sample exists.',

  'monitor.now.load': 'Load avg',

  'monitor.now.disk': 'Disk used',

  'monitor.now.diskRead': 'Disk read',

  'monitor.now.diskWrite': 'Disk write',

  'monitor.now.diskIops': 'Disk IOPS',

  'monitor.now.swap': 'Swap',

  'monitor.now.temp': 'Temp',

  'monitor.now.processes': 'Processes',

  'monitor.now.uptime': 'Uptime',

  'monitor.now.lastSample': 'Last sample',

  'monitor.now.tempValue': 'CPU {cpu} · disk {disk}',

  'monitor.now.iopsValue': '{read} read / {write} write',

  'monitor.status.ok': 'Collecting',

  'monitor.status.pending': 'Pending',

  'monitor.status.failing': 'Failing',

  'monitor.status.backoff': 'Backing off',

  'monitor.status.disabled': 'Collection off',

  'monitor.notice.disabled.title': 'Monitoring collection is disabled',

  'monitor.notice.disabled.text':
    'DUNLIN_MONITORING_ENABLED is false, so no new samples are collected. Stored history stays readable here.',

  'monitor.notice.pending.title': 'Waiting for the first collection',

  'monitor.notice.pending.text':
    'This host has not succeeded yet. Collection runs every 60 seconds by default, so the first readings may appear shortly.',

  'monitor.notice.failing.title': 'Metrics collection is failing',

  'monitor.notice.failing.text': 'Last attempt {time}: {failure}. {hint}',

  'monitor.notice.backoff.title': 'Metrics collection is backing off',

  'monitor.notice.backoff.text': 'Last attempt {time}: {failure}. {retry}. {hint}',

  'monitor.notice.retryAt': 'Next retry at {time}',

  'monitor.notice.retryAuto': 'Dunlin retries on its own after the backoff',

  'monitor.failure.host_key_unverified': 'Host key not trusted',

  'monitor.failure.host_key_mismatch': 'Host key changed',

  'monitor.failure.credential_missing': 'Credential missing',

  'monitor.failure.credential_unreadable': 'Credential unreadable',

  'monitor.failure.private_key_invalid': 'Private key rejected',

  'monitor.failure.private_key_passphrase_required': 'Private key passphrase missing',

  'monitor.failure.auth_failed': 'Authentication failed',

  'monitor.failure.connection_failed': 'Connection failed',

  'monitor.failure.timeout': 'Timed out',

  'monitor.failure.exec_failed': 'Remote command failed',

  'monitor.failure.parse_failed': 'Output could not be parsed',

  'monitor.failure.unsupported_host': 'Not a supported Linux host',

  'monitor.failure.canceled': 'Collection was canceled',

  'monitor.failure.internal_error': 'Server error',

  'monitor.failure.unknown': 'Collection failed ({code})',

  'monitor.failure.hint.key':
    'Background collection never trusts a key on its own. Test the connection and confirm the fingerprint, or Forget host key in Servers if it changed.',

  'monitor.failure.hint.credential':
    'Update the password or private key for this host in Servers, then test the connection.',

  'monitor.failure.hint.connection':
    'Check the address, port, network, proxy or jump host in Servers. The next collection retries automatically.',

  'monitor.failure.hint.unsupported':
    'Collection reads Linux /proc and /sys. Non-Linux hosts cannot be sampled.',

  'monitor.failure.hint.generic':
    'The next collection retries automatically. Check the Dunlin logs if it keeps failing.',

  'monitor.error.unavailable.title': 'Monitoring is not available',

  'monitor.error.unavailable.text':
    'This server instance does not provide the monitoring read API. Unavailable monitoring is not shown as zero.',

  'monitor.error.notFound.title': 'Host not found',

  'monitor.error.notFound.text': 'This host is no longer on the server or the link is stale.',

  'monitor.error.validation.title': 'The history request was rejected',

  'monitor.error.validation.text':
    'The server did not accept the range or bucket parameters. Try again or pick another range.',

  'bottomNav.label': 'Main navigation',
  'rail.collapse': 'Collapse host list',
  'rail.expand': 'Expand host list',
  'rail.resize': 'Resize host list',

  'terminal.tab.menu': 'Tab actions',
  'terminal.tab.menuLabel': 'Actions for {title}',
  'terminal.tab.rename': 'Rename…',
  'terminal.tab.renameInput': 'Tab name',
  'terminal.tab.renameSave': 'Save name',
  'terminal.tab.renameCancel': 'Cancel rename',
  'terminal.tab.renameFailed': 'Could not rename: {message}',
  'terminal.tab.moveGroup': 'Move to group',
  'terminal.tab.moveDefault': 'No group',
  'terminal.tab.moveLeft': 'Move left',
  'terminal.tab.moveRight': 'Move right',
  'terminal.tab.moveStart': 'Move to start',
  'terminal.tab.moveEnd': 'Move to end',
  'terminal.tab.closeOthers': 'Close other tabs',
  'terminal.tab.closeEnded': 'Close ended tabs',
  'terminal.tab.closeOthersConfirm.title': 'Close the other tabs?',
  'terminal.tab.closeOthersConfirm.text':
    'Choose what happens to the SSH sessions behind the other {count} tabs. Each session gets the same action; nothing is closed silently. The active tab stays open.',
  'terminal.tab.closeEndedConfirm.title': 'Close the ended tabs?',
  'terminal.tab.closeEndedConfirm.text':
    'The {count} ended tabs are only scrollback; their records are removed with DELETE. No SSH session is running.',
  'terminal.tab.closeOthers.confirm': 'Close tabs',
  'terminal.tab.closeOthers.busy': 'Closing…',
  'terminal.tab.closeOthers.failed': 'Could not close all tabs: {message}',
  'terminal.tab.group.new': 'New group…',
  'terminal.tab.group.rename': 'Rename group…',
  'terminal.tab.group.delete': 'Delete group',
  'terminal.tab.group.nameLabel': 'Group name',
  'terminal.tab.group.namePlaceholder': 'e.g. Ops',
  'terminal.tab.group.nameInvalid': 'Use 1–40 characters.',
  'terminal.tab.group.renameTitle': 'Rename the {name} group',
  'terminal.tab.group.deleteTitle': 'Delete the {name} group?',
  'terminal.tab.group.deleteText':
    'Its {count} tabs move back to No group. The sessions themselves are untouched.',
  'terminal.tab.group.deleteConfirm': 'Delete group',
  'terminal.tab.group.manage': 'Manage groups…',
  'terminal.tab.group.manageTitle': 'Tab groups',
  'terminal.tab.group.manageText':
    'Groups exist only in this browser tab: they are not saved and reset on reload.',
  'terminal.tab.group.empty': 'No groups yet. Create one and move tabs into it.',
  'terminal.tab.group.newTitle': 'New tab group',
  'terminal.tab.group.collapse': 'Collapse group {name}',
  'terminal.tab.group.expand': 'Expand group {name}',
  'terminal.tab.group.members': '{count} tabs',
  'terminal.tab.group.ungrouped': 'No group',
  'terminal.tab.dragHint':
    'Drag tabs to reorder. Alt+Shift+Left/Right moves the focused tab; the order resets on reload.',
  'terminal.tab.menuHint': 'Shift+F10 or the context-menu key opens this menu.',
  'terminal.pinch.zoom': 'Terminal font size: {size}px',
  'terminal.touch.select': 'Copy selected text',
  'terminal.touch.selectAll': 'Select all visible',
  'terminal.touch.cancel': 'Cancel selection',
  'terminal.touch.selected': '{count} characters selected',
  'terminal.touch.paste': 'Paste',
  'terminal.touch.label': 'Selection actions',
  'terminal.touch.noSelection': 'No text to copy.',
  'terminal.touch.sent': 'Pasted into the session.',
  'terminal.touch.copyAll': 'Copy all visible',

  'terminal.tab.group.create': 'Create group',
  'terminal.tab.group.manageAction': 'Manage groups',
  'terminal.tab.group.nameDuplicate': 'A group with that name already exists.',
  'terminal.tab.closeOthers.suspendAll': 'Suspend all sessions',
  'terminal.tab.closeOthers.endAll': 'End all SSH sessions',
  'terminal.tab.closeOthers.each': 'Each session is closed through the same Suspend/End path as the single-tab dialog; a failure stops the run and is reported here.',
} as const;

export type MessageKey = keyof typeof en;

export const zh: Record<MessageKey, string> = {
  'common.retry': '重试',
  'common.loading': '载入中…',
  'common.planned': '后续阶段实现',

  'theme.label': '主题',
  'theme.system': '跟随系统',
  'theme.light': '浅色',
  'theme.dark': '深色',
  'theme.toggleLabel': '主题：{mode}。切换到 {next}。',

  'language.label': '语言',
  'language.en': 'English',
  'language.zh': '中文',
  'language.toggleLabel': '将界面语言切换为 {language}',

  'boot.restoring': '正在恢复会话…',
  'boot.error.title': '无法连接 Dunlin 服务器',
  'boot.error.text': '服务器没有响应。请确认 Dunlin 正在运行，然后重试。',

  'auth.aside.label': '关于 Dunlin',
  'auth.statement': '一个可以离开、再回来的终端。',
  'auth.aside.note': 'SSH 会话保存在你的 Dunlin 服务器上，而不是这个浏览器标签页里。',
  'auth.fact.deployment': '部署方式',
  'auth.fact.deploymentValue': '自托管 · 单管理员',
  'auth.fact.access': '登录方式',
  'auth.fact.accessValue': '密码 + TOTP',
  'auth.fact.hostKeys': '主机密钥',
  'auth.fact.hostKeysValue': '首次连接时固定',
  'auth.aside.foot': 'Dunlin · 自托管 · 单管理员',
  'auth.topNote': 'Dunlin · 访问',

  'setup.title': '初始化 Dunlin',
  'setup.lede': '为这台服务器创建唯一的管理员账号。初始化只能执行一次；之后都在这里登录。',
  'setup.username.label': '用户名',
  'setup.username.hint': '3–32 个字符：字母、数字、点、下划线或连字符。',
  'setup.password.label': '密码',
  'setup.password.hint': '12–256 个字符。空格也计入长度，不会被去掉。',
  'setup.token.label': 'Setup Token',
  'setup.token.hint':
    '此部署设置了 DUNLIN_SETUP_TOKEN，因此需要填写。请从服务器环境变量中复制。',
  'setup.token.off':
    '此部署不需要 Setup Token。如果设置了 DUNLIN_SETUP_TOKEN，此表单会要求在此填写。',
  'setup.submit': '创建管理员并登录',
  'setup.submitting': '正在创建管理员…',
  'setup.foot': 'Dunlin 无法发送重置密码邮件。请把密码保存在密码管理器中。',
  'setup.error.username': '用户名需为 3–32 个字符，只能包含字母、数字、点、下划线或连字符。',
  'setup.error.password': '密码需为 12–256 个字符（空格计入）。',
  'setup.error.token': '请输入部署时设置的 Setup Token。',

  'login.title': '登录 Dunlin',
  'login.lede': '使用这台服务器的管理员账号。登录不会连接任何 SSH 主机。',
  'login.username.label': '用户名',
  'login.username.placeholder': 'admin',
  'login.password.label': '密码',
  'login.submit': '登录',
  'login.submitting': '正在登录…',
  'login.foot':
    '连续 5 次密码错误会锁定管理员账号 15 分钟。TOTP 错误计入 IP 限制，不会锁定账号。两种限制到期后都会自动解除。',
  'login.error.username': '请输入用户名。',
  'login.error.password': '请输入密码。',

  'totp.title': '两步验证',
  'totp.lede.totp': '输入你用于 Dunlin 的身份验证器当前显示的 6 位验证码。',
  'totp.lede.recovery': '输入 16 位恢复码之一。短横线和空格可省略，不区分大小写。',
  'totp.code.label': '6 位验证码',
  'totp.code.hint': '验证码每 30 秒更换一次，每个验证码只能使用一次。',
  'totp.code.placeholder': '000000',
  'totp.recovery.label': '恢复码',
  'totp.recovery.hint': '16 位字符；短横线和空格可省略，不区分大小写。每个恢复码只能使用一次。',
  'totp.recovery.placeholder': 'xxxx-xxxx-xxxx-xxxx',
  'totp.switchToRecovery': '改用恢复码',
  'totp.switchToTotp': '改用身份验证器验证码',
  'totp.hint': '本次验证在 5 分钟内有效。连续 5 次错误会结束本次验证；请重新用密码登录获取新的验证。',
  'totp.submit': '验证并登录',
  'totp.submitting': '正在验证…',
  'totp.expiresIn': '验证将在 {time} 后过期。',
  'totp.signInAgain': '重新登录',
  'totp.wrongAccount': '不是这个账号？',
  'totp.backToSignIn': '返回登录',
  'totp.error.code': '请输入身份验证器显示的 6 位验证码。',
  'totp.error.recovery': '恢复码应为 16 位字母和数字（可含短横线或空格）。',

  'error.invalid_credentials.title': '用户名或密码错误',
  'error.invalid_credentials.text':
    '请检查用户名和密码后重试。连续 5 次密码错误后，管理员账号会被锁定 15 分钟。',
  'error.account_locked.title': '管理员账号已锁定',
  'error.account_locked.text':
    '连续 5 次密码错误后，登录会暂停 {wait}。提前重试不会缩短锁定时间；锁定到期前，即使密码正确也会被拒绝。',
  'error.rate_limited.title': '此网络尝试次数过多',
  'error.rate_limited.text':
    '连续 20 次失败后，Dunlin 封锁了此 IP 地址 {wait}。请等封锁到期后重试。重启 Dunlin 可立即解除封锁。',
  'error.setup_token_required.title': '需要 Setup Token',
  'error.setup_token_required.text':
    '此部署设置了 DUNLIN_SETUP_TOKEN。请输入服务器环境变量中的令牌后重试。',
  'error.invalid_setup_token.title': 'Setup Token 不正确',
  'error.invalid_setup_token.text': '请核对服务器上的 DUNLIN_SETUP_TOKEN，然后重试。',
  'error.already_initialized.title': 'Dunlin 已初始化',
  'error.already_initialized.text': '管理员账号已存在。请改用该账号登录。',
  'error.invalid_code.title': '验证码未被接受',
  'error.invalid_code.text':
    '请确认设备时间准确，并输入当前验证码。本次验证仍然有效，每个验证码只能使用一次。',
  'error.mfa_challenge_invalid.title': '本次登录验证已失效',
  'error.mfa_challenge_invalid.text':
    '它已过期或已被使用。请重新用密码登录，获取新的 5 分钟验证。',
  'error.too_many_attempts.title': '错误次数过多',
  'error.too_many_attempts.text':
    '本次登录验证在连续 5 次错误后结束。请重新用密码登录，获取新的 5 分钟验证。TOTP 错误不会锁定管理员账号。',
  'error.validation.title': '请检查填写内容',
  'error.validation.text': '服务器未接受这些填写内容，请修正后重试。',
  'error.csrf_failed.title': '会话令牌未被接受',
  'error.csrf_failed.text': '请刷新页面以恢复当前会话，然后重试。',
  'error.origin_not_allowed.title': '请求来源不被允许',
  'error.origin_not_allowed.text': '请确认页面与 Dunlin 使用同一地址访问，然后重试。',
  'error.unauthenticated.title': '会话已失效',
  'error.unauthenticated.text': '请重新登录。',
  'error.network.title': '无法连接 Dunlin 服务器',
  'error.network.text': '请确认服务器正在运行，且此页面仍然打开，然后重试。',
  'error.internal.title': '服务器发生意外错误',
  'error.internal.text': '请重试。如果持续失败，请查看 Dunlin 日志。',
  'error.generic.title': '请求未完成',
  'error.generic.text': '请重试。如果持续失败，请刷新页面。',
  'error.not_found.title': '未找到',
  'error.not_found.text': '请求的内容不存在或已被移除。',

  'rail.label': '主机',
  'rail.home': 'Dunlin 首页',
  'rail.heading': '主机',
  'rail.loading': '正在载入主机…',
  'rail.loadError': '无法载入主机列表。',
  'rail.empty.title': '还没有主机',
  'rail.empty.text': '添加第一台 SSH 主机后，它会显示在这里。打开服务器页面添加主机、确认主机密钥后再连接。',
  'rail.empty.action': '打开服务器页面',
  'rail.ungrouped': '未分组',
  'rail.status.online': '在线',
  'rail.status.offline': '离线',
  'rail.status.unknown': '尚未探测',
  'rail.controlNav': '控制',
  'rail.servers': '服务器',
  'rail.keys': 'API 密钥',
  'rail.audit': '审计日志',
  'rail.quick': '快速连接',
  'rail.settings': '设置',
  'rail.account.role': '管理员',
  'rail.foot': '自托管 · 单管理员',
  'rail.openMenu': '显示主机',
  'rail.closeMenu': '隐藏主机',
  'rail.backdrop': '关闭导航',
  'rail.latency': '{ms} ms',

  'topbar.backTo': '返回 {host}',
  'topbar.backToHosts': '返回主机',
  'topbar.views.label': '主机视图',
  'topbar.view.terminal': '终端',
  'topbar.view.files': '文件',
  'topbar.view.monitor': '监控',
  'topbar.hostNotLoaded': '主机列表不可用',

  'pages.servers.title': '服务器',
  'pages.servers.subtitle': 'SSH 主机、分组与凭据',
  'pages.keys.title': 'API 密钥',
  'pages.keys.subtitle': '为 Agent API 提供的受限访问',
  'pages.audit.title': '审计日志',
  'pages.audit.subtitle': '登录、主机变更、会话与 API 活动',
  'pages.settings.title': '设置',
  'pages.settings.subtitle': '安全、会话与外观',
  'pages.quick.title': '快速连接',
  'pages.quick.subtitle': '不保存主机的单次 SSH 会话',

  'quick.form.title': '快速连接',
  'quick.form.lede': '打开一个不保存主机的 SSH shell。地址和凭据只用于本次连接，不会被保存。',
  'quick.form.tabTitle': '标签名称（可选）',
  'quick.form.credentialHint': '只用于本次连接，对话框关闭后即丢弃。',
  'quick.form.note':
    '此表单中的内容不会被保存。运行中的会话在服务端只保留地址、端口、用户名和标签名；连接建立后凭据即不再保留。',
  'quick.action.connect': '连接',
  'quick.action.connecting': '正在连接…',
  'quick.action.new': '新建连接',
  'quick.validation.title': '请输入 1–100 个字符，且不含控制字符。',
  'quick.validation.password': '请输入 SSH 密码。',
  'quick.validation.privateKey': '请输入私钥。',
  'quick.empty.title': '还没有快速连接',
  'quick.empty.text':
    '连接到一台主机而不保存它。快速会话由 Dunlin 服务端持有，直到你结束它，并与已保存主机的会话一样出现在“会话”列表中。',
  'quick.empty.note': '关闭浏览器标签不会结束会话。服务重启会结束它，之后不会恢复。',

  'quick.error.auth_failed.title': '认证失败',
  'quick.error.auth_failed.text': 'SSH 服务器拒绝了用户名或凭据。请检查后重试。',
  'quick.error.connection_failed.title': '无法连接到主机',
  'quick.error.connection_failed.text': '请检查地址、端口、网络、跳板机或代理，然后重试。',
  'quick.error.private_key_invalid.title': '私钥未被接受',
  'quick.error.private_key_invalid.text': '私钥无法解析或口令错误。请修正后重试。',
  'quick.error.private_key_passphrase_required.title': '私钥需要口令',
  'quick.error.private_key_passphrase_required.text': '这个私钥已加密。请输入口令后重试。',
  'quick.error.credential_unreadable.title': '凭据不可用',
  'quick.error.credential_unreadable.text': '无法读取跳板机或代理已保存的凭据。请在“服务器”中更新后重试。',
  'quick.error.credential_missing.title': '缺少凭据',
  'quick.error.credential_missing.text': '请输入本次连接的密码或私钥，或在“服务器”中更新跳板机凭据。',
  'quick.error.too_many_sessions.title': '打开的会话过多',
  'quick.error.too_many_sessions.text': 'Dunlin 持有的会话数已达上限。请在“会话”中结束一个会话后再试。',
  'quick.error.not_found.title': '跳板机已不存在',
  'quick.error.not_found.text': '所选跳板机已不再保存。请选择其他跳板机或改为直连。',
  'quick.error.server_shutting_down.title': 'Dunlin 正在关闭',
  'quick.error.server_shutting_down.text': '服务正在停止，无法新建会话。请在其重启后再试。',
  'quick.error.network_error.title': '无法连接 Dunlin 服务',
  'quick.error.network_error.text': '请求没有得到响应。请确认 Dunlin 正在运行，然后再试。',
  'quick.error.validation_error.title': '连接请求被拒绝',
  'quick.error.validation_error.text': 'Dunlin 未接受该连接：{message}',

  'servers.list.title': '主机',
  'servers.list.meta': '{hosts} 台主机 · {groups} 个分组',
  'servers.columns.host': '主机',
  'servers.columns.address': '地址',
  'servers.columns.user': '用户',
  'servers.columns.status': '状态',
  'servers.columns.group': '分组',
  'servers.columns.connection': '连接方式',
  'servers.columns.auth': '认证',
  'servers.columns.latency': '延迟',
  'servers.connection.direct': '直连',
  'servers.connection.via': '经 {host}',
  'servers.empty.title': '还没有主机',
  'servers.empty.text':
    '添加第一台 SSH 主机，打开终端、浏览文件并采集监控。凭据加密保存，永远不会回传到此浏览器。',

  'settings.appearance.title': '外观',
  'settings.appearance.theme.title': '主题',
  'settings.appearance.theme.desc': '未选择时跟随操作系统。',
  'settings.appearance.language.title': '语言',
  'settings.appearance.language.desc': '界面语言。选择会保存在此浏览器中。',
  'settings.security.title': '安全',
  'settings.account.title': '账号',
  'settings.account.desc': '{username} · 单管理员',
  'settings.account.totp': '两步验证',
  'settings.account.totpOn': '已启用',
  'settings.account.totpOff': '未启用',
  'settings.account.signOut': '退出登录',
  'settings.account.signingOut': '正在退出…',
  'settings.account.signOutDesc': '结束此浏览器会话；由服务器保留的 SSH 会话继续运行。',

  'host.placeholder.terminal.title': '终端将在后续阶段提供',
  'host.placeholder.terminal.text':
    '这里是主机工作区的外壳。xterm.js 终端、会话标签与 WebSocket 传输将在后续阶段加入。会话状态由 Dunlin 服务端持有。',
  'host.placeholder.files.title': '文件将在后续阶段提供',
  'host.placeholder.files.text': 'SFTP 浏览、预览与传输队列将在这里加入。',
  'host.placeholder.monitor.title': '监控将在后续阶段提供',
  'host.placeholder.monitor.text': 'CPU、内存与网络的 Tideline 信号图将在这里加入。',
  'host.placeholder.note': '这里不显示占位数据，避免被误认为实时读数。',
  'host.auth.key': '密钥',
  'host.auth.password': '密码',
  'host.notFound.title': '未找到主机',
  'host.notFound.subtitle': '不在主机列表中',
  'host.notFound.text': '主机 #{id} 不在列表中。它可能已被删除，或链接已过期。',

  'notfound.title': '页面不存在',
  'notfound.subtitle': '没有匹配的页面',
  'notfound.text': '此地址不对应任何 Dunlin 页面。请检查链接，或返回主机工作区。',

  'shell.skipToContent': '跳到主要内容',

  /* ---------- 管理页面：通用 ---------- */
  'common.cancel': '取消',
  'common.close': '关闭',
  'common.closeDialog': '关闭对话框',
  'common.copyFailed': '复制失败。请选中内容后手动复制。',

  /* ---------- 管理页面：错误 ---------- */
  'error.invalid_current_password.title': '当前密码不正确',
  'error.invalid_current_password.text': '请确认输入的是此账号的密码。本次未做任何更改，修正后重试。',
  'error.totp_already_enabled.title': '两步验证已经开启',
  'error.totp_already_enabled.text': '如需绑定新的验证器，请先关闭两步验证。重新绑定只会替换尚未确认的设置。',
  'error.totp_not_enabled.title': '两步验证未开启',
  'error.totp_not_enabled.text': '没有可关闭的两步验证。请刷新页面查看当前状态。',
  'error.totp_not_setup.title': '没有待确认的绑定',
  'error.totp_not_setup.text': '本次绑定已过期或被替换。请重新开始绑定，并输入新的验证码。',
  'error.host_key_token_invalid.title': '主机密钥确认已过期',
  'error.host_key_token_invalid.text': '没有信任任何密钥。请重新运行“测试连接”，查看当前指纹后再确认。',
  'error.host_key_unverified.title': '主机密钥尚未信任',
  'error.host_key_unverified.text': '请先测试连接并确认指纹，再建立连接。',
  'error.host_key_mismatch.title': '主机密钥不一致',
  'error.host_key_mismatch.text': '服务器提供的密钥与已固定的不同，连接被拒绝。请通过可信途径核对主机；如确实是预期变更，请在服务器的“忘记主机密钥”后重新确认新密钥。',
  'error.host_in_use.title': '主机正在被使用',
  'error.host_in_use.text': '另一台主机将它用作跳板机。请先移除那台主机的引用。',
  'error.group_name_taken.title': '分组名称已被使用',
  'error.group_name_taken.text': '请换一个名称，分组名称不能重复。',
  'error.api_key_name_taken.title': '密钥名称已被使用',
  'error.api_key_name_taken.text': '已有一个活动密钥使用此名称。请换一个名称，或先吊销旧密钥。',
  'error.api_key_revoked.title': '此密钥已被吊销',
  'error.api_key_revoked.text': '已吊销的密钥无法编辑。请新建一个密钥。',
  'error.api_key_limit_reached.title': 'API 密钥数量已达上限',
  'error.api_key_limit_reached.text': '每个部署最多 50 个活动密钥。请吊销不再需要的密钥后重试。',
  'error.credential_missing.title': '尚未保存凭据',
  'error.credential_missing.text': '请添加此主机需要的密码或私钥，然后重新测试。',
  'error.credential_unreadable.title': '无法读取已存凭据',
  'error.credential_unreadable.text': '主密钥已变更或已存数据损坏。请重新保存凭据。',
  'error.private_key_invalid.title': '私钥未被接受',
  'error.private_key_invalid.text': '已存私钥无法解析或口令错误。请替换私钥和口令。',
  'error.private_key_passphrase_required.title': '私钥需要口令',
  'error.private_key_passphrase_required.text': '已存私钥已加密，但没有保存口令。请同时替换私钥和口令。',
  'error.auth_failed.title': '认证失败',
  'error.auth_failed.text': '服务器拒绝了用户名或凭据。请检查用户名和已存的密码或密钥，然后重新测试。',
  'error.connection_failed.title': '无法连接到主机',
  'error.connection_failed.text': '请检查地址、端口、网络、代理或跳板机，然后重新测试。',

  /* ---------- 管理页面：服务器 ---------- */
  'servers.list.caption': '已保存的服务器',
  'servers.add': '添加服务器',
  'servers.columns.actions': '操作',
  'servers.status.offline': '离线',
  'servers.row.test': '测试 {host}',
  'servers.row.edit': '编辑 {host}',
  'servers.row.delete': '删除 {host}',
  'servers.empty.note': '凭据加密保存，永远不会回传到此浏览器。',
  'servers.loading': '正在载入主机…',
  'servers.connection.proxy': '经 {type} 代理',

  'servers.form.editTitle': '编辑服务器',
  'servers.form.newTitle': '新建服务器',
  'servers.form.newSubtitle': '地址、认证与连接选项',
  'servers.form.name': '名称',
  'servers.form.group': '分组',
  'servers.form.ungrouped': '未分组',
  'servers.form.address': '主机',
  'servers.form.port': '端口',
  'servers.form.username': '用户名',
  'servers.form.authType': '认证方式',
  'servers.form.password': '密码',
  'servers.form.privateKey': '私钥',
  'servers.form.passphrase': '口令（可选）',
  'servers.form.passphraseHint': '仅用于带口令的加密私钥。无口令的私钥请留空。',
  'servers.form.credentialWriteHint': '保存时会写入新凭据。已保存的凭据不会再次显示。',
  'servers.form.credentialWriteHintNew': '可以先留空：创建服务器后再在这里写入凭据。Dunlin 不会再次显示它。',
  'servers.form.credentialStored': '已保存',
  'servers.form.replace': '替换',
  'servers.form.cancelReplace': '保留已存凭据',
  'servers.form.removeCredential': '移除凭据',
  'servers.form.removingCredential': '正在移除…',
  'servers.form.pinnedHostKey': '已固定的主机密钥',
  'servers.form.pinnedHostKeyHint': '移除已固定的密钥不会信任新密钥。请重新测试连接并确认指纹；这是密钥不一致后的恢复路径。',
  'servers.form.term': 'TERM',
  'servers.form.jumpHost': '跳板机',
  'servers.form.jumpNone': '无（直连）',
  'servers.form.jumpHint': '只能选择已保存的主机；最多 5 跳，且不能成环。跳板机与出站代理互斥。',
  'servers.form.proxy': '代理',
  'servers.form.proxyNone': '直连',
  'servers.form.proxyHost': '代理主机',
  'servers.form.proxyPort': '代理端口',
  'servers.form.proxyUsername': '代理用户名（可选）',
  'servers.form.proxyUsernameHint': '代理要求认证时作为用户名发送。',
  'servers.form.proxyPassword': '代理密码',
  'servers.form.proxyPasswordHint': '已保存代理密码。输入新密码可替换它。',
  'servers.form.proxyPasswordHintNew': '与 SSH 凭据分开保存，且不会再次显示。',
  'servers.form.removeProxyCredential': '移除代理密码',
  'servers.form.env': '环境变量',
  'servers.form.envEmpty': '没有环境变量。只添加可以明文保存的值。',
  'servers.form.envName': '环境变量名',
  'servers.form.envValue': '环境变量值',
  'servers.form.envAdd': '添加变量',
  'servers.form.envRemove': '移除变量',
  'servers.form.color': '颜色',
  'servers.form.colorNone': '不设置颜色',
  'servers.form.colorCustom': '自定义颜色（保留）',
  'servers.form.colorHint': '用于列表与侧栏里的主机标记；默认使用状态点。',
  'servers.color.seaGlass': '海玻璃',
  'servers.color.tideBlue': '潮汐蓝',
  'servers.color.buoyYellow': '浮标黄',
  'servers.color.kelpGreen': '海藻绿',
  'servers.color.signalRed': '信号红',
  'servers.form.icon': '图标',
  'servers.form.iconNone': '不设置图标',
  'servers.form.iconCustom': '自定义图标（保留）',
  'servers.form.iconHint': '在侧栏与列表中显示在主机名旁的小图标。',
  'servers.icon.server': '服务器',
  'servers.icon.archive': '归档',
  'servers.icon.home': '主目录',
  'servers.icon.folder': '文件夹',
  'servers.icon.file': '文件',
  'servers.icon.chart': '监控',

  'servers.form.notes': '备注（可选）',
  'servers.form.sortOrder': '排序',
  'servers.form.sortOrderHint': '同一分组内数值越小越靠前。',
  'servers.form.test': '测试连接',
  'servers.form.testing': '正在测试…',
  'servers.form.save': '保存更改',
  'servers.form.saving': '正在保存…',
  'servers.form.create': '创建服务器',
  'servers.form.delete': '删除服务器',

  'servers.validation.name': '请输入 1–100 个字符的名称。',
  'servers.validation.address': '请输入不含端口、路径和空格的主机名或 IP 地址。',
  'servers.validation.port': '请输入 1–65535 的端口。',
  'servers.validation.username': '请输入不含空格的用户名。',
  'servers.validation.term': 'TERM 不能包含空格。',
  'servers.validation.sortOrder': '排序必须是整数。',
  'servers.validation.notes': '备注最多 4096 个字符。',
  'servers.validation.envName': '只能使用 A–Z、a–z、0–9 和 _，并以字母或 _ 开头。',
  'servers.validation.envValue': '值最多 1024 个字符。',
  'servers.validation.envDuplicate': '“{name}” 已经定义。',
  'servers.validation.proxyHost': '请输入代理主机名或 IP 地址。',
  'servers.validation.proxyPort': '请输入 1–65535 的代理端口。',
  'servers.validation.proxyPassword': '请输入代理密码，或取消替换。',
  'servers.validation.credentialPassword': '请输入密码，或取消替换。',
  'servers.validation.credentialKey': '请输入私钥，或取消替换。',

  'servers.test.ok': '连接成功，耗时 {ms} ms',
  'servers.test.failed': '连接测试失败',
  'servers.test.code.host_key_unverified': '主机密钥尚未信任。请先确认指纹再连接。',
  'servers.test.code.host_key_mismatch': '主机密钥与已固定的不一致，连接被拒绝。',
  'servers.test.code.credential_missing': '此主机缺少当前认证方式所需的凭据。请添加密码或私钥，保存后重新测试。',
  'servers.test.code.credential_unreadable': '已存凭据无法解密。请重新保存凭据。',
  'servers.test.code.private_key_invalid': '已存私钥无法解析或口令错误。请替换私钥。',
  'servers.test.code.private_key_passphrase_required': '已存私钥已加密，但没有保存口令。请连同口令一起替换私钥。',
  'servers.test.code.auth_failed': '认证失败。请检查用户名和凭据。',
  'servers.test.code.connection_failed': '无法连接到主机。请检查地址、端口、网络、代理或跳板机。',
  'servers.test.code.internal_error': '测试时服务器发生内部错误。请重试；如持续失败，请查看 Dunlin 日志。',
  'servers.test.code.unknown': '连接测试失败：{message}',

  'servers.delete.title': '删除 {host}？',
  'servers.delete.text': '服务器及其已保存的凭据会被移除。已固定的主机密钥与监控数据按 API 规则处理。',
  'servers.delete.knownHosts': '删除服务器不会移除 known_hosts 中按地址固定的主机密钥。它会继续按地址固定；如不再信任，请在主机密钥列表中手动忘记。',
  'servers.delete.confirm': '删除服务器',
  'servers.delete.deleting': '正在删除…',

  'servers.groups.manage': '管理分组',
  'servers.groups.title': '主机分组',
  'servers.groups.description': '分组决定主机列表和侧栏的顺序与归类。',
  'servers.groups.newName': '新分组名称',
  'servers.groups.namePlaceholder': '例如 Lab',
  'servers.groups.nameError': '请输入 1–64 个字符的名称。',
  'servers.groups.create': '创建分组',
  'servers.groups.creating': '正在创建…',
  'servers.groups.empty': '还没有分组。创建一个分组来归类主机。',
  'servers.groups.hostCount': '{count} 台主机',
  'servers.groups.rename': '重命名',
  'servers.groups.renameLabel': '{name} 的新名称',
  'servers.groups.save': '保存',
  'servers.groups.delete': '删除',
  'servers.groups.deleteTitle': '删除分组 “{name}”？',
  'servers.groups.deleteText': '分组内的主机不会被删除，它们会变为未分组。',
  'servers.groups.deleteNotice': '主机仍会保留，并移入“未分组”。',
  'servers.groups.deleteConfirm': '删除分组',
  'servers.groups.deleting': '正在删除…',

  'hostkey.address': '主机',
  'hostkey.algorithm': '观测算法',
  'hostkey.fingerprint': 'SHA-256 指纹',
  'hostkey.publicKey': '公钥',
  'hostkey.forget': '忘记主机密钥',
  'hostkey.forgetting': '正在忘记…',
  'hostkey.copyFingerprint': '复制主机指纹',
  'hostkey.forgotten.title': '已移除固定的密钥',
  'hostkey.forgotten.text': '旧密钥已忘记。请重新测试连接，查看新密钥并像首次连接一样确认它。',
  'hostkey.confirm.title': '确认 {target} 的主机密钥',
  'hostkey.confirm.lede': 'Dunlin 尚未为此地址固定密钥。连接前请核对指纹是否可信。',
  'hostkey.confirm.trust': '信任密钥并连接',
  'hostkey.confirm.trusting': '正在信任…',
  'hostkey.confirm.compareHint': '在主机上运行 ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub 可看到相同指纹。请核对完整值，不要只看开头。',
  'hostkey.confirm.noCredentialsTitle': '尚未发送任何凭据。',
  'hostkey.confirm.noCredentialsText': 'Dunlin 在认证之前检查主机密钥，并在你信任它之前拒绝连接。',
  'hostkey.confirm.expiry': '本次确认在 10 分钟内有效。过期后请重新运行“测试连接”查看密钥。',
  'hostkey.mismatch.title': '{target} 的主机密钥不一致',
  'hostkey.mismatch.lede': '服务器上的密钥与 Dunlin 为这个地址固定的指纹不一致，连接被拒绝。',
  'hostkey.mismatch.refused.title': '连接被拒绝',
  'hostkey.mismatch.refused.text': '没有发送凭据。主机密钥变化可能意味着服务器重装或 SSH 配置改变，也可能是连接被劫持。这里不提供“仍然信任”的操作。',
  'hostkey.mismatch.pinned': '已固定记录',
  'hostkey.mismatch.pinnedBadge': '此前已信任',
  'hostkey.mismatch.observed': '当前观测',
  'hostkey.mismatch.observedBadge': '未受信任',
  'hostkey.mismatch.next': '接下来怎么做',
  'hostkey.mismatch.next1': '通过可信途径直接在主机上核对新指纹。',
  'hostkey.mismatch.next2': '只有确认变更是预期时，才使用“忘记主机密钥”移除固定记录。',
  'hostkey.mismatch.next3': '重新测试连接。Dunlin 会把新密钥当作首次连接，要求你确认。仅移除旧记录不会自动信任新密钥。',

  /* ---------- 管理页面：API 密钥 ---------- */
  'keys.list.title': '密钥列表',
  'keys.list.meta': '{count} 个密钥 · 用于 Agent API',
  'keys.list.caption': 'API 密钥',
  'keys.add': '新建 API 密钥',
  'keys.loading': '正在载入 API 密钥…',
  'keys.loadError.title': '无法载入 API 密钥',
  'keys.loadError.text': '请确认 Dunlin 服务器正在运行，然后重试。',
  'keys.empty.title': '还没有 API 密钥',
  'keys.empty.text': 'API 密钥让脚本与智能体调用 Agent API。请为每个密钥只授予它需要的权限；密钥可随时吊销。',
  'keys.empty.action': '创建 API 密钥',
  'keys.empty.note': '密钥值只在创建时显示一次，之后无法再查看。',
  'keys.columns.name': '名称',
  'keys.columns.permissions': '权限',
  'keys.columns.created': '创建时间',
  'keys.columns.lastUsed': '最后使用',
  'keys.columns.status': '状态',
  'keys.columns.actions': '操作',
  'keys.row.edit': '编辑 {name}',
  'keys.status.active': '活动',
  'keys.status.revoked': '已吊销',
  'keys.lastUsed.never': '从未使用',
  'keys.saved': '更改已保存。新权限对下一次 API 调用生效。',
  'keys.revokedNotice': '密钥已吊销。使用它的请求现在会失败。',
  'keys.form.newTitle': '创建 API 密钥',
  'keys.form.newSubtitle': '为密钥命名，并只授予它需要的权限',
  'keys.form.editTitle': '编辑 API 密钥',
  'keys.form.note': '密钥值只在创建时显示一次，之后无法查看。权限更改对新的 API 调用生效。',
  'keys.form.revokedNote': '此密钥已吊销，无法编辑或再次使用。它的名称可供新密钥使用。',
  'keys.form.revokedAt': '吊销于 {date}',
  'keys.form.lastUsedMeta': '最后使用 {date}',
  'keys.form.name': '密钥名称',
  'keys.form.permissions': '权限',
  'keys.form.revoke': '吊销密钥',
  'keys.form.create': '创建密钥',
  'keys.form.creating': '正在创建…',
  'keys.form.save': '保存更改',
  'keys.form.saving': '正在保存…',
  'keys.form.close': '关闭',
  'keys.validation.name': '请输入 1–64 个字符的名称。',
  'keys.validation.permissions': '请至少选择一项权限。',
  'keys.permission.hosts.name': '主机',
  'keys.permission.hosts.desc': '添加、编辑与移除服务器。',
  'keys.permission.sessions.name': '会话',
  'keys.permission.sessions.desc': '创建、列出、挂起与关闭终端会话。',
  'keys.permission.terminal_io.name': '终端交互',
  'keys.permission.terminal_io.desc': '发送输入并读取实时终端输出。',
  'keys.permission.commands.name': '命令',
  'keys.permission.commands.desc': '执行一次性命令并读取结果。',
  'keys.permission.sftp.name': 'SFTP',
  'keys.permission.sftp.desc': '浏览、上传、下载与修改文件。',
  'keys.permission.metrics.name': '监控',
  'keys.permission.metrics.desc': '读取主机监控历史。',
  'keys.permission.audit.name': '审计',
  'keys.permission.audit.desc': '读取审计日志。',
  'keys.oneTime.title': '复制你的新 API 密钥',
  'keys.oneTime.lede': '完整密钥只会显示这一次。关闭此对话框后无法再查看；如果丢失，请吊销该密钥并新建一个。',
  'keys.oneTime.keyLabel': 'API 密钥',
  'keys.oneTime.copy': '复制密钥',
  'keys.oneTime.copied': '已复制',
  'keys.oneTime.warning': '仅显示一次。Dunlin 只保存哈希。不要把它粘贴到聊天、工单或日志中。',
  'keys.oneTime.done': '我已保存密钥',
  'keys.revoke.title': '吊销 {name}？',
  'keys.revoke.text': '使用此密钥的请求会立即失败。吊销不可撤销；如需再次访问，请新建密钥。',
  'keys.revoke.keep': '保留密钥',
  'keys.revoke.confirm': '吊销密钥',
  'keys.revoke.revoking': '正在吊销…',

  /* ---------- 管理页面：审计日志 ---------- */
  'audit.list.title': '事件记录',
  'audit.list.meta': '{count} 条事件',
  'audit.list.metaEmpty': '没有事件',
  'audit.list.caption': '审计日志',
  'audit.list.order': '最新在前',
  'audit.list.end': '已到日志末尾',
  'audit.loading': '正在载入审计事件…',
  'audit.loadError.title': '无法载入审计日志',
  'audit.loadError.text': '请确认 Dunlin 服务器正在运行，然后重试。',
  'audit.loadMore': '载入更早的事件',
  'audit.empty.title': '还没有审计事件',
  'audit.empty.text': '登录、主机与密钥变更、会话活动与 SFTP 传输都会记录在这里。',
  'audit.emptyFiltered.title': '没有符合筛选条件的审计事件',
  'audit.emptyFiltered.text': '此范围内没有符合所选动作与结果的事件。试试放宽筛选。日志记录登录、主机与密钥变更、会话活动及 SFTP 传输。',
  'audit.filters.label': '筛选审计日志',
  'audit.filters.action': '按动作筛选',
  'audit.filters.outcome': '按结果筛选',
  'audit.filters.allActions': '全部动作',
  'audit.filters.allOutcomes': '全部结果',
  'audit.filters.clear': '清除筛选',
  'audit.columns.time': '时间',
  'audit.columns.event': '事件',
  'audit.columns.actor': '操作者',
  'audit.columns.outcome': '结果',
  'audit.columns.source': '来源',
  'audit.columns.target': '目标',
  'audit.columns.actions': '操作',
  'audit.outcome.success': '成功',
  'audit.outcome.failure': '失败',
  'audit.actor.unknown': '未知',
  'audit.row.showDetail': '显示详情',
  'audit.row.hideDetail': '隐藏详情',
  'audit.detail.empty': '此事件没有额外详情。',
  'audit.detail.requestId': '请求 ID',
  'audit.detail.userAgent': 'User agent',
  'audit.detail.userAgentEmpty': '未记录',
  'audit.detail.key.name': '名称',
  'audit.detail.key.method': '方式',
  'audit.detail.key.stage': '阶段',
  'audit.detail.key.reason': '原因',
  'audit.detail.key.current': '当前会话',
  'audit.detail.key.sessions_revoked': '撤销的会话数',
  'audit.detail.key.recovery_codes_generated': '生成的恢复码数',
  'audit.detail.key.recovery_codes_remaining': '剩余恢复码数',
  'audit.detail.key.auth_type': '认证方式',
  'audit.detail.key.password': '密码',
  'audit.detail.key.private_key': '私钥',
  'audit.detail.key.passphrase': '口令',
  'audit.detail.key.proxy_type': '代理类型',
  'audit.detail.key.host_key': '主机密钥',
  'audit.detail.key.fingerprint_sha256': '指纹',
  'audit.detail.key.created': '新建',
  'audit.detail.key.prefix': '密钥前缀',
  'audit.detail.key.last4': '密钥后缀',
  'audit.detail.key.permissions': '权限',
  'audit.detail.key.previous_name': '原名称',
  'audit.detail.key.host_id': '主机 ID',
  'audit.detail.key.host_name': '主机',
  'audit.detail.key.title': '标题',
  'audit.detail.key.state': '状态',
  'audit.detail.key.path': '路径',
  'audit.detail.key.to': '目标路径',
  'audit.detail.key.from': '源路径',
  'audit.detail.key.recursive': '递归',
  'audit.detail.key.paths': '路径列表',
  'audit.detail.key.path_count': '路径数量',
  'audit.detail.key.mode': '权限位',
  'audit.detail.key.size': '大小',
  'audit.detail.key.overwritten': '已覆盖',
  'audit.detail.key.api_key_id': 'API 密钥 ID',
  'audit.detail.key.cols': '列数',
  'audit.detail.key.rows': '行数',
  'audit.detail.key.input_bytes': '输入字节数',
  'audit.detail.key.resizes': '调整次数',
  'audit.detail.key.duration_ms': '耗时（毫秒）',
  'audit.detail.key.exit_code': '退出码',
  'audit.detail.key.timed_out': '已超时',
  'audit.detail.key.truncated': '已截断',
  'audit.detail.key.stdout_bytes': '标准输出字节数',
  'audit.detail.key.stderr_bytes': '标准错误字节数',
  'audit.detail.key.account_locked': '账号已锁定',
  'audit.detail.key.attempts_exhausted': '尝试次数耗尽',
  'audit.action.auth.setup': '初始化',
  'audit.action.auth.login': '登录',
  'audit.action.auth.logout': '退出登录',
  'audit.action.auth.passwordChange': '修改密码',
  'audit.action.auth.totpSetup': '开始绑定 TOTP',
  'audit.action.auth.totpEnable': '启用 TOTP',
  'audit.action.auth.totpDisable': '关闭 TOTP',
  'audit.action.sessionRevoked': '撤销会话',
  'audit.action.hostCreated': '创建主机',
  'audit.action.hostUpdated': '更新主机',
  'audit.action.hostDeleted': '删除主机',
  'audit.action.hostCredentialUpdated': '更新主机凭据',
  'audit.action.hostCredentialRemoved': '移除主机凭据',
  'audit.action.hostProxyCredentialUpdated': '更新代理密码',
  'audit.action.hostProxyCredentialRemoved': '移除代理密码',
  'audit.action.hostGroupCreated': '创建主机分组',
  'audit.action.hostGroupUpdated': '更新主机分组',
  'audit.action.hostGroupDeleted': '删除主机分组',
  'audit.action.knownHostTrusted': '信任主机密钥',
  'audit.action.knownHostRemoved': '忘记主机密钥',
  'audit.action.terminalSessionCreated': '创建终端会话',
  'audit.action.terminalSessionRenamed': '重命名终端会话',
  'audit.action.terminalSessionSuspended': '挂起终端会话',
  'audit.action.terminalSessionResumed': '恢复终端会话',
  'audit.action.terminalSessionEnded': '结束终端会话',
  'audit.action.terminalSessionDeleted': '移除终端会话',
  'audit.action.sftpMkdir': '新建文件夹',
  'audit.action.sftpRename': '重命名文件',
  'audit.action.sftpCopy': '复制文件',
  'audit.action.sftpMove': '移动文件',
  'audit.action.sftpDelete': '删除文件',
  'audit.action.sftpChmod': '修改权限',
  'audit.action.sftpUpload': '上传文件',
  'audit.action.apiKeyCreated': '创建 API 密钥',
  'audit.action.apiKeyUpdated': '更新 API 密钥',
  'audit.action.apiKeyRevoked': '吊销 API 密钥',
  'audit.action.agentTerminalAttached': 'Agent 接入终端',
  'audit.action.agentTerminalDetached': 'Agent 断开终端',
  'audit.action.agentCommandExecuted': 'Agent 执行命令',
  'audit.action.agentCommandFailed': 'Agent 命令失败',

  /* ---------- 管理页面：设置 ---------- */
  'settings.password.title': '密码',
  'settings.password.lastChanged': '上次修改于 {date}。',
  'settings.password.change': '修改密码',
  'settings.password.current': '当前密码',
  'settings.password.new': '新密码',
  'settings.password.newHint': '12–256 个字符。空格计入长度，不会被裁剪。',
  'settings.password.confirm': '确认新密码',
  'settings.password.submit': '修改密码',
  'settings.password.saving': '正在修改…',
  'settings.password.error.current': '请输入当前密码。',
  'settings.password.error.length': '请使用 12–256 个字符。空格计入长度。',
  'settings.password.error.confirm': '两次输入的新密码不一致。',
  'settings.password.sessionsHint': '修改密码会让其它所有浏览器会话退出登录。当前会话保持登录。',
  'settings.password.success': '密码已修改。其它会话已退出登录。',
  'settings.password.successRevoked': '密码已修改。{count} 个其它会话已退出登录；当前会话保持登录。',

  'settings.totp.title': '两步验证',
  'settings.totp.enabledDesc': '已启用 TOTP。每次登录都需要输入 6 位验证码。',
  'settings.totp.disabledDesc': '尚未启用。开启后，每次登录都需要输入验证器应用中的 6 位验证码。',
  'settings.totp.enabledNote': '如果丢失验证器，可使用恢复码，或用密码加当前验证码关闭两步验证。恢复码仅在启用时显示一次，服务器只保存哈希。',
  'settings.totp.enable': '开启两步验证',
  'settings.totp.disable': '关闭',
  'settings.totp.enableForm.password': '当前密码',
  'settings.totp.enableForm.passwordHint': '确认此更改由你本人操作。密码不会被更改。',
  'settings.totp.enableForm.code': '验证器应用中的 6 位验证码',
  'settings.totp.enableForm.codeHint': '输入当前验证码。它每 30 秒更新一次，且每个验证码只能使用一次。',
  'settings.totp.enableForm.submit': '开启两步验证',
  'settings.totp.enableForm.submitting': '正在验证…',
  'settings.totp.disableTitle': '关闭两步验证？',
  'settings.totp.disableText': '关闭后，登录只需密码。请用当前密码和当前的 TOTP 验证码或恢复码确认。',
  'settings.totp.disableForm.password': '当前密码',
  'settings.totp.disableForm.code': '当前验证码或恢复码',
  'settings.totp.disableForm.codeHint': '6 位验证器验证码，或 16 位恢复码之一。',
  'settings.totp.disable.codeRequired': '请输入当前的 6 位验证码或恢复码。',
  'settings.totp.disableConfirm': '关闭两步验证',
  'settings.totp.disabling': '正在关闭…',
  'settings.totp.enabledNotice': '两步验证已开启。请妥善保管恢复码。',
  'settings.totp.disabledNotice': '两步验证已关闭。现在登录只需要密码。',
  'settings.totp.codeInvalid.title': '验证码未被接受',
  'settings.totp.codeInvalid.text': '请确认设备时间准确，再输入当前验证码。本次未做任何更改，可以重试。',
  'settings.totp.setup.lede': '用验证器应用扫描二维码，然后确认一个验证码。之后每次登录都需要输入验证码。',
  'settings.totp.setup.currentPassword': '当前密码',
  'settings.totp.setup.currentPasswordHint': '开始新的绑定需要输入当前密码。密码不会被更改。',
  'settings.totp.setup.warning': '开始设置会生成新的待确认密钥。在两步验证开启前不要关闭此页面；密钥只显示这一次。',
  'settings.totp.setup.start': '显示设置密钥',
  'settings.totp.setup.starting': '正在准备…',
  'settings.totp.setup.passwordRequired.title': '需要输入密码',
  'settings.totp.setup.passwordRequired.text': '请输入当前密码以继续。',
  'settings.totp.setup.qrAlt': '用于把 {issuer} 账号 {account} 添加到验证器应用的二维码',
  'settings.totp.setup.qrCaption': '用任意 TOTP 验证器扫描。{issuer} · {account}',
  'settings.totp.setup.qrUnavailable': '此处无法绘制二维码。请手动输入设置密钥。',
  'settings.totp.setup.setupKey': '设置密钥',
  'settings.totp.setup.uri': 'otpauth URI',
  'settings.totp.setup.manualHint': '无法扫描？手动输入设置密钥：基于时间、6 位、30 秒周期。设置期间才会显示密钥；启用两步验证后 Dunlin 会加密保存密钥。',
  'settings.totp.setup.oneTimeHint': '此页面只显示一次密钥。启用两步验证后，刷新或关闭页面都会丢弃它；需要重新开始设置获取新密钥。',
  'settings.totp.copyKey': '复制设置密钥',
  'settings.totp.copyUri': '复制 otpauth URI',
  'settings.totp.copied': '已复制',

  'settings.recovery.title': '保存你的恢复码',
  'settings.recovery.lede': '如果丢失验证器，这 10 个一次性恢复码是重新登录的方式。它们只显示一次；Dunlin 只保存哈希。',
  'settings.recovery.listLabel': '恢复码',
  'settings.recovery.copyAll': '全部复制',
  'settings.recovery.download': '下载 .txt',
  'settings.recovery.warning': '仅显示一次。关闭此对话框后恢复码将丢失。如果丢失，请在设置中关闭再重新开启两步验证，以生成新的恢复码。',
  'settings.recovery.foot': '每个恢复码只能登录一次。在两步验证登录页面，恢复码与验证器验证码使用同一个输入框。',
  'settings.recovery.confirm': '我已保存这些恢复码 — 继续',

  'settings.sessions.title': '活跃会话',
  'settings.sessions.desc': '遇到不认识的会话时，请撤销它。当前会话请在账号面板中退出登录。',
  'settings.sessions.refresh': '刷新',
  'settings.sessions.loading': '正在载入活跃会话…',
  'settings.sessions.empty': '没有活跃会话。',
  'settings.sessions.thisDevice': '此设备',
  'settings.sessions.unknownDevice': '未知浏览器',
  'settings.sessions.created': '创建于 {date}',
  'settings.sessions.lastSeen': '最后活跃 {date}',
  'settings.sessions.expires': '到期 {date}',
  'settings.sessions.currentNote': '当前浏览器',
  'settings.sessions.revoke': '撤销',
  'settings.sessions.revokeAria': '撤销会话 {device}',
  'settings.sessions.revokeTitle': '撤销这个会话？',
  'settings.sessions.revokeText': '在那里登录的浏览器会立即退出登录。Dunlin 持有的 SSH 会话会继续运行。',
  'settings.sessions.revokeDevice': '{device} · {ip}',
  'settings.sessions.revokeConfirm': '撤销会话',
  'settings.sessions.revoking': '正在撤销…',
  'settings.sessions.revokedNotice': '会话已撤销。',

  'settings.account.role': '角色',
  'settings.account.roleDesc': '单管理员 — 此服务器上没有其它账号。',
  'settings.account.passwordChanged': '密码修改时间',
  'settings.account.passwordChangedDesc': '上次修改于 {date}。',

  // 终端工作台（合并追加）
    'common.save': '保存',

  'terminal.tabs.label': '终端会话',

  'terminal.action.new': '新建会话',

  'terminal.action.sessions': '会话',

  'terminal.action.creating': '正在打开会话…',

  'terminal.tab.close': '关闭 {title}',

  'terminal.tab.unread': '有新输出',

  'terminal.state.running': '运行中',

  'terminal.state.suspended': '已挂起',

  'terminal.state.ended': '已结束',

  'terminal.state.attached': '已接入',

  'terminal.tab.connecting': '连接中',

  'terminal.loading': '正在载入会话…',

  'terminal.loadError.title': '无法载入会话',

  'terminal.loadError.text': '会话列表未能载入。页面载入失败不影响服务端已经持有的 SSH 会话。',

  'terminal.empty.title': '{host} 上没有打开的会话',

  'terminal.empty.text':
    '会话由 Dunlin 服务端持有，而不在此浏览器中。启动一个 shell 开始操作 {host}；在你结束它之前，它会一直保持打开。',

  'terminal.empty.note': 'Dunlin 服务重启会结束 SSH 会话，之后不会恢复。',

  'terminal.empty.endedNote': '已结束的会话记录会保留在“会话”中，直到你移除它们。',

  'terminal.empty.openSessions': '打开会话列表',

  'terminal.connecting': '正在连接 {host}…',

  'terminal.reconnect.title': '连接已断开 — 正在重连 {host}',

  'terminal.reconnect.detail':
    'SSH 会话仍在服务端运行。连接恢复后，终端会带着回滚内容继续工作。',

  'terminal.reconnect.attempts': '第 {attempt} 次尝试 · {seconds} 秒后重试',

  'terminal.reconnect.retrying': '第 {attempt} 次尝试 · 正在重试',

  'terminal.reconnect.cause.heartbeat': '连接错过了一次心跳。',

  'terminal.reconnect.cause.slow_consumer': '终端读取速度落后于服务端输出。',

  'terminal.reconnect.cause.network': '网络连接中断。',

  'terminal.reconnect.manual': '立即重试',

  'terminal.suspended.title': '会话已挂起',

  'terminal.suspended.detail': 'SSH 会话仍在服务端运行。恢复后即可继续。',

  'terminal.suspended.restore': '恢复',

  'terminal.replaced.title': '已被另一个连接接管',

  'terminal.replaced.detail':
    '另一个 Dunlin 页面接入了此会话。shell 并未结束；在这里重新接回即可拿回控制权。',

  'terminal.replaced.reattach': '重新接回',

  'terminal.ended.title': '会话已结束',

  'terminal.ended.reason.user_requested': 'SSH 会话被要求结束。',

  'terminal.ended.reason.shell_exited': '远端 shell 已退出。',

  'terminal.ended.reason.connection_lost': 'SSH 连接中断。',

  'terminal.ended.reason.server_shutdown': 'Dunlin 已关闭。重启后不会恢复 SSH 会话。',

  'terminal.ended.reason.server_restart': 'Dunlin 已重启。重启后不会恢复 SSH 会话。',

  'terminal.ended.reason.unknown': 'SSH 会话已结束。',

  'terminal.ended.new': '新建会话',

  'terminal.ended.openSessions': '打开会话列表',

  'terminal.ended.closeTab': '关闭标签',

  'terminal.error.title': '终端连接已停止',

  'terminal.error.protocol_error': '终端连接发生协议错误，已停止。',

  'terminal.error.session_gone': '此会话已不存在，可能已被移除或在别处结束。',

  'terminal.error.connection_failed': '无法建立终端连接。',

  'terminal.error.unauthenticated': 'Dunlin 登录已过期。请重新登录后再连接。',

  'terminal.error.reconnect': '重新连接',

  'terminal.error.remove': '关闭标签',

  'terminal.rejoin.title': '会话已接回',

  'terminal.rejoin.away': '离开 {duration} · 已恢复回滚内容',

  'terminal.rejoin.restored': '已恢复回滚内容',

  'terminal.rejoin.truncated': '更早的输出已裁剪',

  'terminal.rejoin.awayTruncated': '离开 {duration} · 已恢复回滚内容，更早的输出已裁剪',

  'terminal.rejoin.restoredTruncated': '已恢复回滚内容，更早的输出已裁剪',

  'terminal.rejoin.at': '接回时间 {time}',

  'terminal.search.label': '在终端中查找',

  'terminal.search.placeholder': '在终端中查找',

  'terminal.search.next': '下一个匹配',

  'terminal.search.previous': '上一个匹配',

  'terminal.search.close': '关闭搜索',

  'terminal.search.noResults': '无结果',

  'terminal.search.count': '第 {index} 个，共 {count} 个',

  'terminal.search.countOnly': '共 {count} 个匹配',

  'terminal.search.many': '超过 {count} 个匹配',

  'terminal.search.hint': '搜索范围为当前页面的终端回滚内容。',

  'terminal.clipboard.copied': '已复制选中内容。',

  'terminal.clipboard.empty': '没有选中任何内容。',

  'terminal.clipboard.copyFailed': '浏览器拒绝了剪贴板访问。',

  'terminal.clipboard.pasteFailed': '浏览器拒绝了剪贴板访问。',

  'terminal.clipboard.pasteUnavailable': '此浏览器不允许在这里读取剪贴板。请使用右键菜单或浏览器原生粘贴快捷键。',

  'terminal.keys.label': '终端按键',

  'terminal.keys.esc': 'Esc',

  'terminal.keys.ctrl': 'Ctrl',

  'terminal.keys.tab': 'Tab',

  'terminal.keys.up': '上方向键',

  'terminal.keys.down': '下方向键',

  'terminal.keys.left': '左方向键',

  'terminal.keys.right': '右方向键',

  'terminal.keys.home': 'Home',

  'terminal.keys.end': 'End',

  'terminal.keys.ctrlArmed': '已按下 Ctrl。下一个输入的字符会以控制字符发送。',

  'terminal.shortcuts.title': '键盘快捷键',

  'terminal.shortcuts.open': '键盘快捷键',

  'terminal.shortcuts.group.terminal': '终端',

  'terminal.shortcuts.group.sessions': '会话',

  'terminal.shortcuts.copy': '复制选中内容',

  'terminal.shortcuts.paste': '粘贴',

  'terminal.shortcuts.search': '搜索回滚内容',

  'terminal.shortcuts.new': '新建会话',

  'terminal.shortcuts.close': '关闭当前标签',

  'terminal.shortcuts.prev': '上一个标签',

  'terminal.shortcuts.next': '下一个标签',
  'terminal.shortcuts.moveLeft': '标签左移',
  'terminal.shortcuts.moveRight': '标签右移',
  'terminal.shortcuts.rename': '重命名标签',
  'terminal.shortcuts.menu': '标签操作菜单',

  'terminal.shortcuts.help': '快捷键列表',

  'terminal.shortcuts.note': '终端获得焦点时，这些快捷键会先由本页面处理，不会发送给远端 shell。',

  'terminal.drawer.title': '会话',

  'terminal.drawer.close': '关闭会话列表',

  'terminal.drawer.sub': '{host} · {user}@{address}',

  'terminal.drawer.note': '会话会一直留在服务端，直到你结束或移除它们。Dunlin 不会自动清理。',

  'terminal.drawer.footNote': 'Dunlin 服务重启会结束 SSH 会话，之后不会恢复。不会自动清理任何会话。',

  'terminal.drawer.empty': '还没有会话。请从终端新建一个。',

  'terminal.drawer.hostRemoved': '主机已删除',

  'terminal.drawer.meta.running': '运行于 {since} 起 · 最近活动 {last}',

  'terminal.drawer.meta.suspended': '最近活动 {last} · SSH 连接保持',

  'terminal.drawer.meta.ended': '结束于 {ended} · {reason}',

  'terminal.drawer.reason.user_requested': '按要求结束',

  'terminal.drawer.reason.shell_exited': 'shell 退出',

  'terminal.drawer.reason.connection_lost': '连接中断',

  'terminal.drawer.reason.server_shutdown': '服务关闭',

  'terminal.drawer.reason.server_restart': '服务重启',

  'terminal.drawer.reason.unknown': '未记录原因',

  'terminal.drawer.action.rename': '重命名',

  'terminal.drawer.action.save': '保存',

  'terminal.drawer.action.cancel': '取消',

  'terminal.drawer.action.suspend': '挂起',

  'terminal.drawer.action.restore': '恢复',

  'terminal.drawer.action.end': '结束',

  'terminal.drawer.action.remove': '移除',

  'terminal.drawer.renameLabel': '会话名称',

  'terminal.drawer.renameError': '请使用 1–100 个字符。不允许控制字符。',

  'terminal.drawer.clearEnded': '清理已结束（{count}）',

  'terminal.drawer.clearEndedEmpty': '清理已结束',

  'terminal.drawer.busy': '正在更新…',

  'terminal.drawer.actionFailed': '未能更新会话：{message}',

  'terminal.drawer.unsavedRename': '上一项重命名保存失败。请先处理它，再编辑另一项。',

  'terminal.drawer.loadError': '会话列表未能刷新，当前显示最后一次已知的记录。',

  'terminal.close.title': '关闭 {title} 标签？',

  'terminal.close.text': '选择这个标签背后的 SSH 会话要如何处理。默认会把它留在服务端，以便之后重新接回。',

  'terminal.close.legend': 'SSH 会话的处理方式',

  'terminal.close.suspend': '挂起会话',

  'terminal.close.suspend.default': '默认',

  'terminal.close.suspend.desc': '把 SSH 连接与终端状态保留在服务端。之后可随时从“会话”中重新接回。',

  'terminal.close.end': '结束 SSH 会话',

  'terminal.close.end.desc': '关闭 shell 并释放连接。此会话的回滚内容会被丢弃。',

  'terminal.close.note':
    '只关闭浏览器标签并不会结束会话，会话仍保留在服务端。Dunlin 服务重启会结束会话且不会恢复。',

  'terminal.close.confirm': '关闭标签',

  'terminal.close.confirming': '正在关闭…',

  'terminal.close.failed': '未能关闭会话：{message}',

  'terminal.create.host_key_unverified.title': '请先确认主机密钥',

  'terminal.create.host_key_unverified.text':
    'Dunlin 还没有见过这台主机的密钥。请先在“服务器”中测试连接并确认密钥，然后再打开会话。',

  'terminal.create.host_key_mismatch.title': '主机密钥已变化',

  'terminal.create.host_key_mismatch.text':
    '主机提供了不同的密钥，Dunlin 拒绝连接。请到“服务器”核对这台主机；发生变化的密钥不会被自动信任。',

  'terminal.create.credential_missing.title': '尚未保存凭据',

  'terminal.create.credential_missing.text': '请先在“服务器”中为这台主机添加密码或私钥，然后再试。',

  'terminal.create.credential_unreadable.title': '无法读取已保存的凭据',

  'terminal.create.credential_unreadable.text': 'Dunlin 无法解密已保存的凭据。请在“服务器”中重新录入。',

  'terminal.create.private_key_invalid.title': '私钥被拒绝',

  'terminal.create.private_key_invalid.text': '已保存的私钥不可用。请在“服务器”中为这台主机替换私钥。',

  'terminal.create.private_key_passphrase_required.title': '私钥需要口令',

  'terminal.create.private_key_passphrase_required.text': '请在“服务器”中为这台主机保存私钥口令，然后再试。',

  'terminal.create.auth_failed.title': 'SSH 服务器拒绝了凭据',

  'terminal.create.auth_failed.text': '请检查“服务器”中这台主机的用户名与密码或密钥，然后再试。',

  'terminal.create.connection_failed.title': '无法连接 {host}',

  'terminal.create.connection_failed.text': 'SSH 连接失败。请检查地址、端口、网络或跳板路径，然后再试。',

  'terminal.create.too_many_sessions.title': '打开的会话过多',

  'terminal.create.too_many_sessions.text': 'Dunlin 持有的会话数已达上限。请在“会话”中结束一个会话后再试。',

  'terminal.create.not_found.title': '这台主机已不再保存',

  'terminal.create.not_found.text': '它已从“服务器”中移除。请重新添加主机后再打开终端。',

  'terminal.create.server_shutting_down.title': 'Dunlin 正在关闭',

  'terminal.create.server_shutting_down.text': '服务正在停止，无法新建会话。请在其重启后再试。',

  'terminal.create.network_error.title': '无法连接 Dunlin 服务',

  'terminal.create.network_error.text': '请求没有得到响应。请确认 Dunlin 正在运行，然后再试。',

  'terminal.create.validation_error.title': '会话请求被拒绝',

  'terminal.create.validation_error.text': 'Dunlin 未接受该请求：{message}',

  'terminal.create.failed.title': '无法打开会话',

  'terminal.create.failed.text': 'Dunlin 未能打开会话：{message}',

  'terminal.create.servers': '打开服务器',

  'terminal.create.retry': '重试',
  'files.loading': '正在载入文件夹…',
  'files.crumbs.label': '当前路径',
  'files.refresh': '刷新文件夹',
  'files.empty.title': '这个文件夹是空的',
  'files.empty.text': '{path} 里还没有内容。上传文件或新建文件夹即可开始。',
  'files.truncated':
    '此处只显示该文件夹的前 {count} 个条目。请进入子文件夹，或通过主机上的 shell 查看其余内容。',
  'files.columns.label': '{host} 上 {path} 中的文件',
  'files.columns.name': '名称',
  'files.columns.size': '大小',
  'files.columns.modified': '修改时间',
  'files.columns.actions': '操作',
  'files.selectAll': '选择此文件夹中的全部条目',
  'files.selectRow': '选择 {name}',
  'files.selected': '已选 {count} 项',
  'files.selection.clear': '清除选择',
  'files.toolbar.upload': '上传文件',
  'files.toolbar.uploadFolder': '上传文件夹',
  'files.toolbar.newFolder': '新建文件夹',
  'files.toolbar.zip': '打包下载 zip',
  'files.toolbar.home': '主目录',
  'files.drop.title': '拖放到此处以上传到 {path}',
  'files.sort.asc': '升序',
  'files.sort.desc': '降序',
  'files.sort.toggle': '按{column}{direction}排序',
  'files.row.actions': '{name} 的操作',
  'files.kind.file': '文件',
  'files.kind.directory': '文件夹',
  'files.kind.symlink': '符号链接',
  'files.kind.other': '其他',

  'files.side.label': '文件详情与传输',
  'files.side.tabs': '文件侧栏',
  'files.side.details': '详情',
  'files.side.transfers': '传输',
  'files.detail.empty.title': '尚未选择',
  'files.detail.empty.text': '选择一个文件或文件夹，查看其路径、大小、修改时间和权限。',
  'files.detail.kindSelected': '{kind} · 已选择',
  'files.detail.location': '位置',
  'files.detail.path': '路径',
  'files.detail.size': '大小',
  'files.detail.modified': '修改时间',
  'files.detail.permissions': '权限',
  'files.detail.linkTarget': '链接目标',
  'files.detail.note':
    '预览为只读。选中文件夹会显示其详情；预览和下载仅适用于文件。',
  'files.detail.multi.title': '已选择 {count} 项',
  'files.detail.multi.copy': '多文件下载会流式打包为一个 zip，不支持续传。',
  'files.detail.multi.note':
    '文件夹会被递归包含。如果 zip 传输中断，需要从头重新开始。',
  'files.detail.multi.download': '下载所选',
  'files.detail.mixedFolders': '包含文件夹（递归打包）',

  'files.action.preview': '预览',
  'files.action.download': '下载',
  'files.action.rename': '重命名',
  'files.action.delete': '删除',
  'files.action.copy': '复制到…',
  'files.action.move': '移动到…',
  'files.action.chmod': '权限',
  'files.action.working': '正在处理…',
  'files.action.saving': '正在保存…',

  'files.dialog.mkdir.title': '新建文件夹',
  'files.dialog.mkdir.label': '文件夹名称',
  'files.dialog.mkdir.hint': '创建在 {path} 下。',
  'files.dialog.mkdir.confirm': '创建文件夹',
  'files.dialog.rename.title': '重命名 {name}',
  'files.dialog.rename.label': '新名称',
  'files.dialog.rename.hint': '原地改名，所在文件夹仍为 {path}。',
  'files.dialog.rename.confirm': '重命名',
  'files.dialog.copy.title': '将 {name} 复制到…',
  'files.dialog.move.title': '将 {name} 移动到…',
  'files.dialog.copy.label': '目标路径',
  'files.dialog.copy.hint': '完整的远端路径，包含新名称。',
  'files.dialog.copy.recursive': '递归复制文件夹内容',
  'files.dialog.copy.recursiveHint':
    '复制文件夹必须启用递归。服务器会以 recursive_required 拒绝非递归的文件夹复制。',
  'files.dialog.move.hint':
    '移动在目标服务器上使用 SFTP 重命名。跨文件系统移动会失败，此时请先复制再删除。',
  'files.dialog.copy.confirm': '复制',
  'files.dialog.move.confirm': '移动',
  'files.dialog.delete.title': '删除 {name}？',
  'files.dialog.delete.titleMany': '删除 {count} 项？',
  'files.dialog.delete.text': '删除后的文件和文件夹无法从 Dunlin 恢复。',
  'files.dialog.delete.recursive': '文件夹内的内容会被递归删除，无法撤销。',
  'files.dialog.delete.confirm': '删除',
  'files.dialog.delete.deleting': '正在删除…',
  'files.dialog.chmod.title': '{name} 的权限',
  'files.dialog.chmod.label': '八进制权限',
  'files.dialog.chmod.hint':
    '3–4 位八进制数字，范围 0000–0777。不支持 setuid、setgid 和 sticky 位。',
  'files.dialog.chmod.current': '当前权限：{mode}',
  'files.dialog.chmod.confirm': '修改权限',
  'files.dialog.cancel': '取消',
  'files.dialog.close': '关闭',

  'files.validate.name.empty': '请输入名称。',
  'files.validate.name.separator': '名称不能包含 / 或 \\ 字符。',
  'files.validate.name.tooLong': '名称超过 255 字节。',
  'files.validate.mode': '请输入 0000–0777 之间的 3–4 位八进制数字。',
  'files.validate.path.empty': '请输入目标路径。',
  'files.validate.path.absolute': '请输入以 / 开头的绝对远端路径。',
  'files.validate.path.trailing': '目标路径不能以 / 结尾。',
  'files.validate.path.same': '目标路径与来源相同。',
  'files.validate.path.inside': '目标路径位于来源文件夹内部。',

  'files.hostkey.unverified.title': '请先在服务器页确认主机密钥',
  'files.hostkey.unverified.text':
    'SFTP 需要已信任的主机密钥。请打开“服务器”中的该主机，运行“测试连接”并确认指纹。信任之前不会发送凭据。',
  'files.hostkey.mismatch.title': '主机密钥已变化 — 连接被拒绝',
  'files.hostkey.mismatch.text':
    '服务器提供的密钥与已固定的不同，因此 Dunlin 拒绝了 SFTP 连接。请通过可信途径核对主机。如果确认这是预期变更，请打开“服务器”中的该主机，选择“忘记主机密钥”，然后重新测试连接。',
  'files.hostkey.openServers': '打开服务器',

  'files.transfers.title': '传输',
  'files.transfers.empty':
    '还没有传输。上传、单文件下载和 zip 下载会在这里显示进度与操作。',
  'files.transfers.clearCompleted': '清除已完成',
  'files.transfers.note':
    '队列不会被保存。离开文件视图或刷新页面会中止进行中的传输；服务器不保存任何传输状态。',
  'files.transfers.count.active': '进行中 {count}',
  'files.transfers.count.queued': '排队 {count}',
  'files.transfers.count.paused': '已暂停 {count}',
  'files.transfers.count.failed': '失败 {count}',
  'files.transfers.count.interrupted': '已中断 {count}',
  'files.transfers.count.done': '已完成 {count}',
  'files.transfers.badge.queued': '排队中',
  'files.transfers.badge.uploading': '上传中',
  'files.transfers.badge.downloading': '下载中',
  'files.transfers.badge.paused': '已暂停',
  'files.transfers.badge.failed': '失败',
  'files.transfers.badge.interrupted': '已中断',
  'files.transfers.badge.done': '完成',
  'files.transfers.to': '到 {path}',
  'files.transfers.toComputer': '到本机',
  'files.transfers.percent': '{percent}%',
  'files.transfers.fraction': '{done} / {total}',
  'files.transfers.unknownTotal': '已接收 {done}',
  'files.transfers.pause': '暂停',
  'files.transfers.resume': '继续',
  'files.transfers.cancel': '取消',
  'files.transfers.remove': '移除',
  'files.transfers.startAgain': '重新开始',
  'files.transfers.overwriteRetry': '覆盖并重试',
  'files.transfers.skip': '跳过',
  'files.transfers.openFolder': '打开文件夹',
  'files.transfers.aria.progress': '{name} 的传输进度',
  'files.transfers.waiting': '主机要求稍候；{seconds} 秒后自动重试。',
  'files.transfers.note.resume':
    '单文件下载会保留已收到的字节。继续后会从 {offset} 接着传。',
  'files.transfers.note.zip':
    '多文件下载会流式打包为一个 zip，不能续传。要重新下载全部文件，请选择“重新开始”。',
  'files.transfers.note.uploadRestart':
    '上传重试会从头开始；SFTP API 不支持断点续传。',
  'files.transfers.note.fallback':
    '文件过大，无法在内存中暂存（或浏览器不支持流式读取），已交给浏览器自身的下载。这条路径不支持进度、暂停和续传。',
  'files.transfers.note.rangeReset': '服务器上的文件已变化，下载已从头开始。',
  'files.transfers.note.rangeExpired': '保存的位置与文件不再匹配，下载已从头开始。',
  'files.transfers.note.canceled': '已取消，已收到的字节已丢弃。',
  'files.transfers.hostChanged': '主机已切换。上一台主机的传输已停止并移除。',

  'files.preview.title': '预览 {name}',
  'files.preview.loading': '正在载入预览…',
  'files.preview.download': '下载文件',
  'files.preview.textLabel': '文件内容',
  'files.preview.imageAlt': '{name} 的预览',
  'files.preview.pdfLabel': '{name} 的 PDF 预览',
  'files.preview.pdfNote': 'PDF 以沙箱策略提供：不能执行脚本，也不能加载外部资源。',
  'files.preview.htmlNote': 'HTML 和 SVG 文件会以纯文本显示，绝不会被渲染或执行。',
  'files.preview.truncated':
    '预览在服务器的预览上限处被截断。下载文件以查看完整内容。',
  'files.preview.kind.text': '文本',
  'files.preview.kind.image': '图片',
  'files.preview.kind.pdf': 'PDF',
  'files.preview.kind.binary': '二进制',
  'files.preview.unavailable': '此文件无法在此预览。',
  'files.preview.reason.too_large': '文件超过了预览上限。',
  'files.preview.reason.binary': '这是二进制文件，不是文本或受支持的图片。',
  'files.preview.reason.not_text': '文件扩展名属于文本类型，但内容不是有效的 UTF-8 文本。',
  'files.preview.reason.unknown': '此文件类型不支持预览。',
  'files.preview.binaryHint':
    '支持的预览：多种源码和日志格式的 UTF-8 文本、PNG、JPEG、GIF、WebP、BMP、ICO、AVIF 与 PDF。HTML 和 SVG 以文本显示。',

  /* SFTP 错误码（API.md §3） */
  'error.permission_denied.title': '权限不足',
  'error.permission_denied.text':
    'SFTP 服务器拒绝了该账号执行此操作。请换一个可写的文件夹，或请主机管理员授予访问权限。',
  'error.no_such_file.title': '主机上未找到该路径',
  'error.no_such_file.text': '路径已不存在。请刷新文件夹后重试。',
  'error.file_exists.title': '该名称已被占用',
  'error.file_exists.text': '请换一个名称；如果操作提供覆盖选项，也可以覆盖现有文件。',
  'error.is_directory.title': '该路径是文件夹',
  'error.is_directory.text': '此操作只适用于文件。请进入该文件夹，或使用 zip 下载来打包文件夹。',
  'error.not_directory.title': '该路径不是文件夹',
  'error.not_directory.text': '此操作需要一个目录。请返回并选择文件夹。',
  'error.directory_not_empty.title': '文件夹不是空的',
  'error.directory_not_empty.text': '请先删除其中的内容，或选择递归删除整个文件夹。',
  'error.recursive_required.title': '需要递归删除',
  'error.recursive_required.text': '该路径是文件夹。请确认递归删除以移除它及其内容。',
  'error.path_not_allowed.title': '不允许该路径',
  'error.path_not_allowed.text':
    '服务器拒绝为此操作使用该路径，例如根目录，或名称不是一个单独的路径分量。',
  'error.file_too_large.title': '文件过大',
  'error.file_too_large.text':
    '文件超过了服务器配置的 SFTP 上限。请在 Dunlin 环境变量中调高上限，或传输较小的文件。',
  'error.too_many_files.title': '一次 zip 的文件过多',
  'error.too_many_files.text':
    '请减少所选文件，或分批下载。已达到服务器的 zip 条目上限。',
  'error.not_previewable.title': '此文件无法预览',
  'error.not_previewable.text': '该文件不是文本、受支持的图片或 PDF。请改为下载。',
  'error.not_supported.title': '服务器不支持此操作',
  'error.not_supported.text':
    '对于覆盖上传，这表示 SFTP 服务器不支持原子重命名。请先下载、删除再重新上传，或换一个路径。',
  'error.too_many_sftp_requests.title': '主机正忙于其它 SFTP 请求',
  'error.too_many_sftp_requests.text':
    'Dunlin 已用满允许的并发 SFTP 连接数。请等待 {wait} 后重试，或等其它传输完成。',
  'error.sftp_timeout.title': 'SFTP 请求超时',
  'error.sftp_timeout.text': '主机未在时限内完成该请求。请检查连接后重试。',
  'error.remote_failure.title': '远端 SFTP 服务器拒绝了该操作',
  'error.remote_failure.text': '操作未能在主机上完成。请重试；如持续失败，请检查主机的 SFTP 服务。',
  'error.remote_io_error.title': '远端 SFTP 服务器出错',
  'error.remote_io_error.text': '主机报告了 I/O 错误。请重试；如持续失败，请检查主机的 SFTP 服务。',
  'error.invalid_range.title': '保存的下载位置已失效',
  'error.invalid_range.text': '文件在部分下载之后已于服务器上变化，下载将从头开始。',

  // 监控页面（合并追加）
    'monitor.title': '主机信号',

  'monitor.loading': '正在载入监控数据…',

  'monitor.refresh': '刷新',

  'monitor.refreshing': '正在刷新…',

  'monitor.openServers': '打开“服务器”',

  'monitor.range.label': '时间范围',

  'monitor.range.1h': '最近 60 分钟',

  'monitor.range.24h': '最近 24 小时',

  'monitor.range.7d': '最近 7 天',

  'monitor.meta.sampled': '每 60 秒采样',

  'monitor.meta.sampledTitle': '默认采集间隔，可通过 DUNLIN_MONITORING_INTERVAL 修改。',

  'monitor.meta.retention': '默认保留 1 年',

  'monitor.meta.retentionTitle': '样本与 Top 进程的默认保留期，可通过 DUNLIN_MONITORING_RETENTION 修改。',

  'monitor.meta.bucket': '聚合为 {bucket}',

  'monitor.meta.samplePerBucket': '每个桶 1 个样本',

  'monitor.meta.updated': '更新于 {time}',

  'monitor.signals.label': '主机信号历史',

  'monitor.signal.cpu': 'CPU',

  'monitor.signal.cpuUnit': '使用率 %',

  'monitor.signal.memory': '内存',

  'monitor.signal.memoryUnit': '已用',

  'monitor.signal.network': '网络',

  'monitor.signal.networkUnit': '入站',

  'monitor.note.peak': '峰值 {peak}',

  'monitor.note.ofTotal': '共 {total}',

  'monitor.note.out': '出站 {value}',

  'monitor.note.lastInRange': '范围内最近值',

  'monitor.chart.aria': '{signal}（{range}）：当前 {current}，峰值 {peak}',

  'monitor.chart.ariaEmpty': '{signal}（{range}）：暂无样本',

  'monitor.chart.loading': '载入中…',

  'monitor.chart.noData': '范围内暂无数据',

  'monitor.signal.emptyTitle': '此时间范围内没有样本',

  'monitor.signal.emptyText': '采集仍在运行，但所选时间范围内没有已保存的样本。可以试试更宽的时间范围。',

  'monitor.signal.emptyTitleDisabled': '采集已关闭 — 尚未保存样本',

  'monitor.signal.emptyTextDisabled': 'DUNLIN_MONITORING_ENABLED=false，此主机尚未采集过。启用采集并重启 Dunlin 后这里才会有数据。',

  'monitor.signal.emptyTitlePending': '等待首次采集',

  'monitor.signal.emptyTextPending': 'Dunlin 默认每 60 秒采集一次此主机。首次成功采集后，这里才会出现曲线。',

  'monitor.process.title': 'Top 进程',

  'monitor.process.meta': '按 CPU',

  'monitor.process.rowAria': '{name}（pid {pid}）：CPU {cpu}，RSS {rss}',

  'monitor.process.noSample.title': '还没有样本',

  'monitor.process.noSample.text': 'Top 进程随每次样本一起保存，首次采集成功后才会出现。',

  'monitor.process.empty.title': '这次样本没有进程快照',

  'monitor.process.empty.text': 'Top 进程已关闭（DUNLIN_MONITORING_TOP_N=0），或采集时没有可读的进程。',

  'monitor.now.title': '当前',

  'monitor.now.empty.title': '还没有读数',

  'monitor.now.empty.text': '最近一次成功采样的读数会显示在这里。在样本产生前不显示任何数值。',

  'monitor.now.load': '负载',

  'monitor.now.disk': '磁盘已用',

  'monitor.now.diskRead': '磁盘读',

  'monitor.now.diskWrite': '磁盘写',

  'monitor.now.diskIops': '磁盘 IOPS',

  'monitor.now.swap': 'Swap',

  'monitor.now.temp': '温度',

  'monitor.now.processes': '进程数',

  'monitor.now.uptime': '运行时间',

  'monitor.now.lastSample': '最近样本',

  'monitor.now.tempValue': 'CPU {cpu} · 磁盘 {disk}',

  'monitor.now.iopsValue': '读 {read} / 写 {write}',

  'monitor.status.ok': '采集中',

  'monitor.status.pending': '等待中',

  'monitor.status.failing': '采集失败',

  'monitor.status.backoff': '退避中',

  'monitor.status.disabled': '采集已关闭',

  'monitor.notice.disabled.title': '监控采集已关闭',

  'monitor.notice.disabled.text': 'DUNLIN_MONITORING_ENABLED=false，不会产生新样本。已保存的历史仍可在此查看。',

  'monitor.notice.pending.title': '等待首次采集',

  'monitor.notice.pending.text': '此主机尚未成功采集过。默认每 60 秒采集一次，首批读数可能很快就会出现在这里。',

  'monitor.notice.failing.title': '指标采集失败',

  'monitor.notice.failing.text': '最近一次尝试（{time}）：{failure}。{hint}',

  'monitor.notice.backoff.title': '指标采集正在退避',

  'monitor.notice.backoff.text': '最近一次尝试（{time}）：{failure}。{retry}。{hint}',

  'monitor.notice.retryAt': '下次重试时间 {time}',

  'monitor.notice.retryAuto': 'Dunlin 会在退避结束后自动重试',

  'monitor.failure.host_key_unverified': '主机密钥尚未信任',

  'monitor.failure.host_key_mismatch': '主机密钥已变化',

  'monitor.failure.credential_missing': '缺少凭据',

  'monitor.failure.credential_unreadable': '凭据无法读取',

  'monitor.failure.private_key_invalid': '私钥被拒绝',

  'monitor.failure.private_key_passphrase_required': '缺少私钥口令',

  'monitor.failure.auth_failed': '认证失败',

  'monitor.failure.connection_failed': '连接失败',

  'monitor.failure.timeout': '超时',

  'monitor.failure.exec_failed': '远程命令失败',

  'monitor.failure.parse_failed': '输出无法解析',

  'monitor.failure.unsupported_host': '不是受支持的 Linux 主机',

  'monitor.failure.canceled': '采集被取消',

  'monitor.failure.internal_error': '服务器错误',

  'monitor.failure.unknown': '采集失败（{code}）',

  'monitor.failure.hint.key': '后台采集不会自行信任主机密钥。请测试连接并确认指纹；如指纹已变化，请在“服务器”中忘记主机密钥后重新确认。',

  'monitor.failure.hint.credential': '请在“服务器”中更新此主机的密码或私钥，然后测试连接。',

  'monitor.failure.hint.connection': '请在“服务器”中检查地址、端口、网络、代理或跳板机。下一次采集会自动重试。',

  'monitor.failure.hint.unsupported': '采集依赖 Linux 的 /proc 与 /sys。非 Linux 主机无法采集。',

  'monitor.failure.hint.generic': '下一次采集会自动重试。如果持续失败，请查看 Dunlin 日志。',

  'monitor.error.unavailable.title': '监控不可用',

  'monitor.error.unavailable.text': '此服务器实例未提供监控读取接口。不可用的监控不会显示为 0。',

  'monitor.error.notFound.title': '未找到主机',

  'monitor.error.notFound.text': '此主机已不在服务器上，或链接已过期。',

  'monitor.error.validation.title': '历史请求被拒绝',

  'monitor.error.validation.text': '服务器未接受时间范围或桶宽参数。请重试或换一个范围。',

  'bottomNav.label': '主导航',
  'rail.collapse': '折叠主机列表',
  'rail.expand': '展开主机列表',
  'rail.resize': '调整主机列表宽度',

  'terminal.tab.menu': '标签操作',
  'terminal.tab.menuLabel': '{title} 的操作',
  'terminal.tab.rename': '重命名…',
  'terminal.tab.renameInput': '标签名称',
  'terminal.tab.renameSave': '保存名称',
  'terminal.tab.renameCancel': '取消重命名',
  'terminal.tab.renameFailed': '无法重命名：{message}',
  'terminal.tab.moveGroup': '移动到分组',
  'terminal.tab.moveDefault': '不分组',
  'terminal.tab.moveLeft': '向左移动',
  'terminal.tab.moveRight': '向右移动',
  'terminal.tab.moveStart': '移到开头',
  'terminal.tab.moveEnd': '移到末尾',
  'terminal.tab.closeOthers': '关闭其他标签',
  'terminal.tab.closeEnded': '关闭已结束标签',
  'terminal.tab.closeOthersConfirm.title': '关闭其他标签？',
  'terminal.tab.closeOthersConfirm.text':
    '请选择其他 {count} 个标签背后的 SSH 会话如何处理。每个会话执行同一动作；不会静默关闭。当前标签保留。',
  'terminal.tab.closeEndedConfirm.title': '关闭已结束标签？',
  'terminal.tab.closeEndedConfirm.text':
    '这 {count} 个已结束标签只是回滚内容，其记录会用 DELETE 删除。没有正在运行的 SSH 会话。',
  'terminal.tab.closeOthers.confirm': '关闭标签',
  'terminal.tab.closeOthers.busy': '正在关闭…',
  'terminal.tab.closeOthers.failed': '未能关闭全部标签：{message}',
  'terminal.tab.group.new': '新建分组…',
  'terminal.tab.group.rename': '重命名分组…',
  'terminal.tab.group.delete': '删除分组',
  'terminal.tab.group.nameLabel': '分组名称',
  'terminal.tab.group.namePlaceholder': '例如：运维',
  'terminal.tab.group.nameInvalid': '请使用 1–40 个字符。',
  'terminal.tab.group.renameTitle': '重命名“{name}”分组',
  'terminal.tab.group.deleteTitle': '删除“{name}”分组？',
  'terminal.tab.group.deleteText': '其中的 {count} 个标签会移回“不分组”。会话本身不受影响。',
  'terminal.tab.group.deleteConfirm': '删除分组',
  'terminal.tab.group.manage': '管理分组…',
  'terminal.tab.group.manageTitle': '标签分组',
  'terminal.tab.group.manageText': '分组只存在于当前浏览器标签页：不会保存，刷新后重置。',
  'terminal.tab.group.empty': '还没有分组。新建一个分组，再把标签移进去。',
  'terminal.tab.group.newTitle': '新建标签分组',
  'terminal.tab.group.collapse': '折叠分组 {name}',
  'terminal.tab.group.expand': '展开分组 {name}',
  'terminal.tab.group.members': '{count} 个标签',
  'terminal.tab.group.ungrouped': '不分组',
  'terminal.tab.dragHint': '拖动标签可调整顺序；聚焦标签后 Alt+Shift+左/右 可移动；顺序在刷新后重置。',
  'terminal.tab.menuHint': 'Shift+F10 或菜单键可打开此菜单。',
  'terminal.pinch.zoom': '终端字号：{size}px',
  'terminal.touch.select': '复制选中内容',
  'terminal.touch.selectAll': '全选可见内容',
  'terminal.touch.cancel': '取消选择',
  'terminal.touch.selected': '已选中 {count} 个字符',
  'terminal.touch.paste': '粘贴',
  'terminal.touch.label': '选择操作',
  'terminal.touch.noSelection': '没有可复制的文本。',
  'terminal.touch.sent': '已粘贴到会话。',
  'terminal.touch.copyAll': '复制全部可见内容',

  'terminal.tab.group.create': '创建分组',
  'terminal.tab.group.manageAction': '管理分组',
  'terminal.tab.group.nameDuplicate': '已存在同名分组。',
  'terminal.tab.closeOthers.suspendAll': '挂起全部会话',
  'terminal.tab.closeOthers.endAll': '结束全部 SSH 会话',
  'terminal.tab.closeOthers.each': '每个会话都走与单标签对话框相同的挂起/结束路径；中途失败会停止并显示在这里。',
};

export const dictionaries: Record<Lang, Record<MessageKey, string>> = { en, zh };
