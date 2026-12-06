import { forwardRef, type AriaRole, type ReactNode, useContext, useEffect, useRef } from "react";
import { ReaderPanelWorkspaceContext } from "./features/reader/readerPanelWorkspace";

type Props = {
  ariaLabel?: string;
  bodyClassName?: string;
  children: ReactNode;
  className?: string;
  description?: string;
  headerActions?: ReactNode;
  onBeforeBack?: () => boolean;
  onClose?: () => void;
  role?: AriaRole;
  title: string;
};

export const ReaderFloatingPanel = forwardRef<HTMLElement, Props>(function ReaderFloatingPanel(
  { ariaLabel, bodyClassName, children, className, description, headerActions, onBeforeBack, onClose, role = "dialog", title },
  ref
) {
  const workspace = useContext(ReaderPanelWorkspaceContext);
  const backRef = useRef<HTMLButtonElement>(null);
  const closeRef = useRef<HTMLButtonElement>(null);
  const inWorkspace = workspace !== null;

  useEffect(() => {
    if (inWorkspace) {
      (backRef.current ?? closeRef.current)?.focus({ preventScroll: true });
    }
  }, [inWorkspace]);

  return (
    <section
      aria-label={ariaLabel ?? title}
      className={["reader-overlay-panel", inWorkspace && "reader-panel-docked", className].filter(Boolean).join(" ")}
      ref={ref}
      role={role}
    >
      <div className="reader-overlay-panel-header reader-panel-header">
        <div>
          <div className="reader-panel-title-row">
            {workspace && !workspace.isHome && onClose ? (
              <button
                className="reader-panel-link reader-panel-link-button reader-panel-back"
                onClick={() => {
                  if (!onBeforeBack || onBeforeBack()) {
                    workspace.showMenu();
                  }
                }}
                ref={backRef}
                type="button"
              >
                ‹ 読書メニュー
              </button>
            ) : null}
            <strong>{title}</strong>
          </div>
          {description ? <p>{description}</p> : null}
        </div>
        {headerActions || onClose ? (
          <div className="reader-panel-header-actions">
            {headerActions}
            {onClose ? (
              <button aria-label={`${title}を閉じる`} className="reader-overlay-panel-close reader-panel-close" onClick={onClose} ref={closeRef} type="button">
                ×
              </button>
            ) : null}
          </div>
        ) : null}
      </div>
      <div className={["reader-overlay-panel-body", bodyClassName].filter(Boolean).join(" ")}>{children}</div>
    </section>
  );
});
