import { useState, type FocusEvent, type KeyboardEvent, type ReactNode } from "react";

// Manual activation keeps arrow navigation from starting a request or discarding edits.
function moveTabFocus(event: KeyboardEvent<HTMLElement>) {
  const tabs = Array.from(event.currentTarget.querySelectorAll<HTMLButtonElement>('[role="tab"]'));
  const index = tabs.indexOf(event.target as HTMLButtonElement);
  if (index < 0) return;
  let next: number;
  switch (event.key) {
    case "ArrowRight": next = (index + 1) % tabs.length; break;
    case "ArrowLeft": next = (index + tabs.length - 1) % tabs.length; break;
    case "Home": next = 0; break;
    case "End": next = tabs.length - 1; break;
    default: return;
  }
  event.preventDefault();
  tabs[next]?.focus();
}

export function useTabs<T extends string>(active: T) {
  const [focused, setFocused] = useState<T | null>(null);
  return {
    listProps: {
      onKeyDown: moveTabFocus,
      onBlur(event: FocusEvent<HTMLElement>) {
        if (!event.currentTarget.contains(event.relatedTarget)) setFocused(null);
      }
    },
    tabProps(value: T) {
      return {
        role: "tab" as const,
        "aria-selected": active === value,
        tabIndex: (focused ?? active) === value ? 0 : -1,
        onFocus: () => setFocused(value)
      };
    }
  };
}

const states = {
  queued: ["queued", "◷"],
  running: ["progress", "◌"],
  completed: ["success", "✓"],
  paused: ["warning", "Ⅱ"],
  interrupted: ["warning", "!"],
  failed: ["danger", "!"],
  canceled: ["neutral", "−"],
  partial: ["info", "i"]
} as const;

function statusStyle(status: string) {
  switch (status) {
    case "ok": case "succeeded": return states.completed;
    case "warn": return states.interrupted;
    case "pausing": return states.paused;
    case "error": case "incompatible": return states.failed;
    default: return Object.hasOwn(states, status) ? states[status as keyof typeof states] : undefined;
  }
}

export function progressTone(status: string) {
  return statusStyle(status)?.[0];
}

export function StatusTag({ status, children }: { status: string; children: ReactNode }) {
  const state = statusStyle(status);
  return (
    <span className="tag" data-tone={state?.[0]}>
      {state && <span aria-hidden="true">{state[1]}</span>}
      {children}
    </span>
  );
}
