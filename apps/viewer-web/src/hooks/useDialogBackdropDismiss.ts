import { type MouseEvent, useRef } from "react";

function isBackdropEvent(event: MouseEvent<HTMLDialogElement>) {
  if (event.target !== event.currentTarget) return false;
  const { top, right, bottom, left } = event.currentTarget.getBoundingClientRect();
  return event.clientX < left || event.clientX >= right || event.clientY < top || event.clientY >= bottom;
}

export function useDialogBackdropDismiss(onDismiss: () => void) {
  const pressedBackdrop = useRef(false);
  return {
    onPointerDown(event: MouseEvent<HTMLDialogElement>) {
      pressedBackdrop.current = isBackdropEvent(event);
    },
    onClick(event: MouseEvent<HTMLDialogElement>) {
      const shouldDismiss = pressedBackdrop.current && isBackdropEvent(event);
      pressedBackdrop.current = false;
      if (shouldDismiss) onDismiss();
    }
  };
}
