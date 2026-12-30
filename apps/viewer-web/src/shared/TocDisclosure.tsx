import { type ReactNode, useId } from "react";

type Props = {
  title: string;
  meta?: ReactNode;
  open: boolean;
  onToggle: () => void;
  children: ReactNode;
};

export function TocDisclosure({ title, meta, open, onToggle, children }: Props) {
  const id = useId();
  return (
    <div className="toc-disclosure">
      <button type="button" aria-controls={id} aria-expanded={open} onClick={onToggle}>
        <svg aria-hidden="true" viewBox="0 0 20 20" width="20" height="20" fill="none" stroke="currentColor"
          strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
          <path d="m7 4 6 6-6 6" />
        </svg>
        <strong>{title}</strong>
        {meta && <span>{meta}</span>}
      </button>
      <div id={id} hidden={!open}>{children}</div>
    </div>
  );
}
