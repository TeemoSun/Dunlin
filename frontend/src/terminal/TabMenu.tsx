import { useEffect, useRef } from 'react';
import { Icon, type IconName } from '../components/Icon';
import { cx } from '../lib/cx';
import { useModalFocus } from './useModalFocus';

export interface TabMenuItem {
  id: string;
  label: string;
  icon?: IconName;
  danger?: boolean;
  disabled?: boolean;
  /** Marks the current group in the "Move to group" list. */
  current?: boolean;
  onSelect: () => void;
}

export interface TabMenuSection {
  id: string;
  label?: string;
  items: TabMenuItem[];
}

export interface TabMenuAnchor {
  x: number;
  y: number;
}

interface TabMenuProps {
  label: string;
  sections: TabMenuSection[];
  anchor: TabMenuAnchor;
  onClose: () => void;
}

const VIEWPORT_MARGIN = 8;

/**
 * Custom context menu for terminal tabs and tab groups (C3). It is not a
 * browser menu: Escape, outside pointer-down, scroll and resize close it, Tab
 * is trapped, focus starts on the first item and returns to the opener.
 * Positioning is written with CSSOM custom properties, never an inline style
 * attribute (style-src 'self' stays intact).
 */
export function TabMenu({ label, sections, anchor, onClose }: TabMenuProps) {
  const menuRef = useRef<HTMLDivElement>(null);

  // Focus the first item, trap Tab, close on Escape and restore focus on close.
  useModalFocus(true, menuRef, onClose);

  useEffect(() => {
    const menu = menuRef.current;
    if (!menu) return;
    const width = menu.offsetWidth || 208;
    const height = menu.offsetHeight || 280;
    const viewportWidth = window.innerWidth || 1024;
    const viewportHeight = window.innerHeight || 768;
    const left = Math.max(
      VIEWPORT_MARGIN,
      Math.min(anchor.x, viewportWidth - width - VIEWPORT_MARGIN),
    );
    const top = Math.max(
      VIEWPORT_MARGIN,
      Math.min(anchor.y, viewportHeight - height - VIEWPORT_MARGIN),
    );
    menu.style.setProperty('--menu-left', `${Math.round(left)}px`);
    menu.style.setProperty('--menu-top', `${Math.round(top)}px`);
  }, [anchor.x, anchor.y]);

  useEffect(() => {
    const onPointerDown = (event: Event) => {
      const menu = menuRef.current;
      if (menu && event.target instanceof Node && menu.contains(event.target)) return;
      onClose();
    };
    const onScroll = () => onClose();
    const onResize = () => onClose();
    document.addEventListener('pointerdown', onPointerDown, true);
    document.addEventListener('mousedown', onPointerDown, true);
    window.addEventListener('scroll', onScroll, true);
    window.addEventListener('resize', onResize);
    window.addEventListener('blur', onScroll);
    return () => {
      document.removeEventListener('pointerdown', onPointerDown, true);
      document.removeEventListener('mousedown', onPointerDown, true);
      window.removeEventListener('scroll', onScroll, true);
      window.removeEventListener('resize', onResize);
      window.removeEventListener('blur', onScroll);
    };
  }, [onClose]);

  const focusables = (): HTMLElement[] =>
    Array.from(
      menuRef.current?.querySelectorAll<HTMLElement>('[role="menuitem"]:not([disabled])') ?? [],
    );

  const onKeyDown = (event: React.KeyboardEvent<HTMLDivElement>) => {
    if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp' && event.key !== 'Home' && event.key !== 'End') {
      return;
    }
    const items = focusables();
    if (items.length === 0) return;
    event.preventDefault();
    const current = items.indexOf(document.activeElement as HTMLElement);
    let next: number;
    if (event.key === 'Home') next = 0;
    else if (event.key === 'End') next = items.length - 1;
    else if (event.key === 'ArrowDown') next = current < 0 ? 0 : (current + 1) % items.length;
    else next = current <= 0 ? items.length - 1 : current - 1;
    items[next]?.focus();
  };

  return (
    <div
      ref={menuRef}
      className="term-menu"
      role="menu"
      aria-label={label}
      onKeyDown={onKeyDown}
      onContextMenu={(event) => event.preventDefault()}
    >
      {sections.map((section) => (
        <div className="term-menu-section" role="presentation" key={section.id}>
          {section.label ? (
            <div className="term-menu-heading" role="presentation">
              {section.label}
            </div>
          ) : null}
          {section.items.map((item) => (
            <button
              key={item.id}
              type="button"
              role="menuitem"
              className={cx('term-menu-item', item.danger && 'is-danger', item.current && 'is-current')}
              disabled={item.disabled}
              aria-current={item.current ? 'true' : undefined}
              onClick={() => {
                if (item.disabled) return;
                item.onSelect();
              }}
            >
              {item.icon ? <Icon name={item.icon} /> : <span className="term-menu-icon-spacer" aria-hidden="true" />}
              <span className="term-menu-label">{item.label}</span>
              {item.current ? <Icon name="check" /> : null}
            </button>
          ))}
        </div>
      ))}
    </div>
  );
}
