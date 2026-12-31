import '@testing-library/jest-dom/vitest';
import { cleanup } from '@testing-library/react';
import { afterEach, beforeEach, vi } from 'vitest';
import { setCsrfToken, setUnauthorizedHandler } from '../api/client';
import { resetReturnPath } from '../router/guards';

// jsdom does not implement matchMedia. Provide a small, observable stub that
// follows the system preference (dark by default) so both themes can be
// exercised without touching the real browser API.
function installMatchMedia(): void {
  Object.defineProperty(window, 'matchMedia', {
    writable: true,
    configurable: true,
    value: vi.fn((query: string) => {
      const listeners = new Set<(event: MediaQueryListEvent) => void>();
      const list: MediaQueryList = {
        matches: false,
        media: query,
        onchange: null,
        addEventListener: (_type: string, listener: EventListenerOrEventListenerObject) => {
          listeners.add(listener as (event: MediaQueryListEvent) => void);
        },
        removeEventListener: (_type: string, listener: EventListenerOrEventListenerObject) => {
          listeners.delete(listener as (event: MediaQueryListEvent) => void);
        },
        addListener: (listener) => {
          if (listener) listeners.add(listener);
        },
        removeListener: (listener) => {
          if (listener) listeners.delete(listener);
        },
        dispatchEvent: () => true,
      };
      return list;
    }),
  });
}

beforeEach(() => {
  installMatchMedia();
  window.history.replaceState(null, '', '/');
  localStorage.clear();
  document.documentElement.setAttribute('data-theme', 'dark');
  document.documentElement.setAttribute('lang', 'en');
  setCsrfToken(null);
  setUnauthorizedHandler(null);
  resetReturnPath();
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});
