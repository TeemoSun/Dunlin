import { useEffect, useRef, type RefObject } from 'react';

const FOCUSABLE =
  'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';

function focusableIn(node: HTMLElement | null): HTMLElement[] {
  if (!node) return [];
  return Array.from(node.querySelectorAll<HTMLElement>(FOCUSABLE)).filter(
    (element) => element.getClientRects().length > 0,
  );
}

/**
 * Shared focus handling for the Sessions drawer and the close-tab dialog:
 * moves focus inside on open, traps Tab, closes on Escape, and restores focus
 * to the previously focused control on close.
 */
export function useModalFocus(
  open: boolean,
  containerRef: RefObject<HTMLElement | null>,
  onClose: () => void,
  initialFocusRef?: RefObject<HTMLElement | null>,
): void {
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;

  useEffect(() => {
    if (!open) return;
    const node = containerRef.current;
    const previous =
      document.activeElement instanceof HTMLElement ? document.activeElement : null;

    const initial = initialFocusRef?.current ?? focusableIn(node)[0] ?? node;
    // Wait one frame so the drawer/dialog has painted before focusing.
    const frame = window.requestAnimationFrame(() => {
      (initial as HTMLElement | null)?.focus?.();
    });

    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        event.stopPropagation();
        onCloseRef.current();
        return;
      }
      if (event.key !== 'Tab') return;
      const focusable = focusableIn(node);
      if (focusable.length === 0) {
        event.preventDefault();
        return;
      }
      const first = focusable[0] as HTMLElement;
      const last = focusable[focusable.length - 1] as HTMLElement;
      const current = document.activeElement;
      if (event.shiftKey) {
        if (current === first || current === node || !node?.contains(current)) {
          event.preventDefault();
          last.focus();
        }
      } else if (current === last || !node?.contains(current)) {
        event.preventDefault();
        first.focus();
      }
    };
    // Bubble phase, so controls inside the overlay (the rename input's own
    // Escape handler) can consume Escape before it closes the overlay.
    document.addEventListener('keydown', onKeyDown);
    return () => {
      window.cancelAnimationFrame(frame);
      document.removeEventListener('keydown', onKeyDown);
      previous?.focus?.();
    };
  }, [open, containerRef, initialFocusRef]);
}
