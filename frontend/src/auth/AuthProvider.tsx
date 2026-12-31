import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from 'react';
import { ApiError, setCsrfToken, setUnauthorizedHandler } from '../api/client';
import {
  getAuthStatus,
  getMe,
  login as loginRequest,
  loginTotp,
  logout as logoutRequest,
  setupAdmin,
} from '../api/endpoints';
import type { AuthSession, SessionInfo, User } from '../api/types';

export type AuthState =
  | { status: 'booting' }
  | { status: 'boot-error' }
  | { status: 'setup'; setupTokenRequired: boolean }
  | { status: 'unauthenticated' }
  | { status: 'authenticated'; user: User; session: SessionInfo };

export interface MfaChallenge {
  challengeToken: string;
  expiresAt: string;
}

export type LoginOutcome = 'authenticated' | 'mfa';

export interface AuthValue {
  state: AuthState;
  csrfToken: string | null;
  mfa: MfaChallenge | null;
  retryBoot: () => Promise<void>;
  setup: (input: { username: string; password: string; setupToken?: string }) => Promise<void>;
  login: (input: { username: string; password: string }) => Promise<LoginOutcome>;
  verifyMfa: (code: string) => Promise<void>;
  clearMfa: () => void;
  logout: () => Promise<void>;
  /**
   * Re-reads `/auth/me` and adopts the returned user/session/CSRF token. Used
   * after account security changes (password, TOTP) so the shell reflects the
   * new server-side state without a reload.
   */
  refreshSession: () => Promise<void>;
}

const AuthContext = createContext<AuthValue | null>(null);

function clearSessionState(): void {
  setCsrfToken(null);
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<AuthState>({ status: 'booting' });
  const [csrfToken, setCsrfState] = useState<string | null>(null);
  const [mfa, setMfa] = useState<MfaChallenge | null>(null);
  const bootedRef = useRef(false);
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const adoptSession = useCallback((session: AuthSession) => {
    setCsrfToken(session.csrf_token);
    setCsrfState(session.csrf_token);
    setMfa(null);
    setState({
      status: 'authenticated',
      user: session.user,
      session: session.session,
    });
  }, []);

  const boot = useCallback(async () => {
    setState({ status: 'booting' });
    try {
      const status = await getAuthStatus();
      if (!mountedRef.current) return;
      if (!status.initialized) {
        clearSessionState();
        setCsrfState(null);
        setState({ status: 'setup', setupTokenRequired: status.setup_token_required });
        return;
      }
      try {
        const session = await getMe();
        if (!mountedRef.current) return;
        adoptSession(session);
      } catch (error) {
        if (!mountedRef.current) return;
        if (error instanceof ApiError && error.status === 401) {
          clearSessionState();
          setCsrfState(null);
          setMfa(null);
          setState({ status: 'unauthenticated' });
          return;
        }
        throw error;
      }
    } catch {
      if (!mountedRef.current) return;
      setState({ status: 'boot-error' });
    }
  }, [adoptSession]);

  useEffect(() => {
    if (bootedRef.current) return;
    bootedRef.current = true;
    void boot();
  }, [boot]);

  // Any non-auth API call that comes back 401 means the session is gone. Drop
  // back to the sign-in screen; the URL guard will move the browser there.
  useEffect(() => {
    setUnauthorizedHandler(() => {
      clearSessionState();
      setCsrfState(null);
      setMfa(null);
      setState((previous) =>
        previous.status === 'authenticated' ? { status: 'unauthenticated' } : previous,
      );
    });
    return () => setUnauthorizedHandler(null);
  }, []);

  const retryBoot = useCallback(async () => {
    bootedRef.current = true;
    await boot();
  }, [boot]);

  const setup = useCallback(
    async (input: { username: string; password: string; setupToken?: string }) => {
      const session = await setupAdmin(
        { username: input.username, password: input.password },
        input.setupToken || undefined,
      );
      adoptSession(session);
    },
    [adoptSession],
  );

  const login = useCallback(async (input: { username: string; password: string }) => {
    const response = await loginRequest(input);
    if (response.mfa_required) {
      if (!response.challenge_token || !response.challenge_expires_at) {
        throw new ApiError(
          'unexpected',
          'The server asked for a second factor but did not return a challenge.',
          500,
        );
      }
      setMfa({
        challengeToken: response.challenge_token,
        expiresAt: response.challenge_expires_at,
      });
      return 'mfa';
    }
    if (!response.user || !response.csrf_token || !response.session) {
      throw new ApiError(
        'unexpected',
        'The server accepted the sign-in but did not return a session.',
        500,
      );
    }
    adoptSession({
      user: response.user,
      csrf_token: response.csrf_token,
      session: response.session,
    });
    return 'authenticated';
  }, [adoptSession]);

  const verifyMfa = useCallback(
    async (code: string) => {
      if (!mfa) {
        throw new ApiError('mfa_challenge_invalid', 'The sign-in challenge is no longer valid.', 401);
      }
      const response = await loginTotp({ challenge_token: mfa.challengeToken, code });
      if (!response.user || !response.csrf_token || !response.session) {
        throw new ApiError(
          'unexpected',
          'The server accepted the code but did not return a session.',
          500,
        );
      }
      adoptSession({
        user: response.user,
        csrf_token: response.csrf_token,
        session: response.session,
      });
    },
    [adoptSession, mfa],
  );

  const clearMfa = useCallback(() => {
    setMfa(null);
  }, []);

  const refreshSession = useCallback(async () => {
    try {
      const session = await getMe();
      if (!mountedRef.current) return;
      adoptSession(session);
    } catch (error) {
      if (!mountedRef.current) throw error;
      if (error instanceof ApiError && error.status === 401) {
        clearSessionState();
        setCsrfState(null);
        setMfa(null);
        setState({ status: 'unauthenticated' });
      }
      throw error;
    }
  }, [adoptSession]);

  const logout = useCallback(async () => {
    try {
      await logoutRequest();
    } catch (error) {
      // A 401 means the session is already gone on the server; either way the
      // local state must be dropped. Other failures keep the user signed in
      // with an error they can retry.
      if (!(error instanceof ApiError) || error.status !== 401) {
        throw error;
      }
    }
    clearSessionState();
    setCsrfState(null);
    setMfa(null);
    setState({ status: 'unauthenticated' });
  }, []);

  const value = useMemo<AuthValue>(
    () => ({
      state,
      csrfToken,
      mfa,
      retryBoot,
      setup,
      login,
      verifyMfa,
      clearMfa,
      logout,
      refreshSession,
    }),
    [state, csrfToken, mfa, retryBoot, setup, login, verifyMfa, clearMfa, logout, refreshSession],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthValue {
  const value = useContext(AuthContext);
  if (!value) {
    throw new Error('useAuth must be used inside AuthProvider');
  }
  return value;
}
