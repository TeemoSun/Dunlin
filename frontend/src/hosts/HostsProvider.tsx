import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react';
import { listHostGroups, listHosts } from '../api/endpoints';
import type { Host, HostGroup } from '../api/types';

export type HostsState =
  | { status: 'loading'; hosts: Host[]; groups: HostGroup[] }
  | { status: 'ready'; hosts: Host[]; groups: HostGroup[] }
  | { status: 'error'; hosts: Host[]; groups: HostGroup[]; error: unknown };

export type HostsValue = HostsState & { reload: () => void };

const HostsContext = createContext<HostsValue | null>(null);

export function HostsProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<HostsState>({ status: 'loading', hosts: [], groups: [] });
  const [nonce, setNonce] = useState(0);

  useEffect(() => {
    let active = true;
    setState((previous) => ({
      status: 'loading',
      hosts: previous.hosts,
      groups: previous.groups,
    }));
    Promise.all([listHosts(), listHostGroups()])
      .then(([hostResponse, groupResponse]) => {
        if (!active) return;
        setState({
          status: 'ready',
          hosts: hostResponse.hosts,
          groups: groupResponse.groups,
        });
      })
      .catch((error: unknown) => {
        if (!active) return;
        setState((previous) => ({
          status: 'error',
          hosts: previous.hosts,
          groups: previous.groups,
          error,
        }));
      });
    return () => {
      active = false;
    };
  }, [nonce]);

  const reload = useCallback(() => setNonce((value) => value + 1), []);

  const value = useMemo<HostsValue>(() => ({ ...state, reload }), [state, reload]);

  return <HostsContext.Provider value={value}>{children}</HostsContext.Provider>;
}

export function useHosts(): HostsValue {
  const value = useContext(HostsContext);
  if (!value) {
    throw new Error('useHosts must be used inside HostsProvider');
  }
  return value;
}
