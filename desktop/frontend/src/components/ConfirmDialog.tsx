import React, { useEffect, useId, useRef } from 'react';

interface ConfirmDialogProps {
  open: boolean;
  title: string;
  description: string;
  note?: string;
  statsLabel?: string;
  cancelLabel: string;
  confirmLabel: string;
  tone?: 'danger' | 'warn' | 'safe';
  onCancel: () => void;
  onConfirm: () => void;
}

/**
 * Native modal <dialog> following Modern Web Guidance:
 * - showModal() for native top-layer, inert page, Esc dismissal & focus return
 * - autofocus on Cancel for destructive confirmations
 * - Monochrome chrome with semantic confirm button only
 */
export const ConfirmDialog: React.FC<ConfirmDialogProps> = ({
  open,
  title,
  description,
  note,
  statsLabel,
  cancelLabel,
  confirmLabel,
  tone = 'danger',
  onCancel,
  onConfirm,
}) => {
  const ref = useRef<HTMLDialogElement>(null);
  const titleId = useId();

  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    if (open && !el.open) {
      el.showModal();
    } else if (!open && el.open) {
      el.close();
    }
  }, [open]);

  const handleClose = () => {
    const el = ref.current;
    if (!el) return;
    const ret = el.returnValue;
    el.returnValue = '';
    if (ret === 'confirm') {
      onConfirm();
    } else {
      onCancel();
    }
  };

  return (
    <dialog ref={ref} className="aera-dialog" aria-labelledby={titleId} onClose={handleClose}>
      <div className="p-6">
        <h1 id={titleId} className="text-base font-semibold tracking-tight">
          {title}
        </h1>
        <p className="mt-1.5 text-sm leading-relaxed" style={{ color: 'var(--text-secondary)' }}>
          {description}
        </p>

        {statsLabel && (
          <div
            className="mt-4 rounded-xl px-3.5 py-2.5 text-sm font-medium tabular-nums"
            style={{ background: 'var(--bg-subtle)' }}
          >
            {statsLabel}
          </div>
        )}

        {note && (
          <p
            className="mt-3 rounded-xl px-3.5 py-2 text-xs leading-relaxed"
            style={{ background: 'var(--status-warn-bg)', color: 'var(--status-warn)' }}
          >
            {note}
          </p>
        )}

        <form method="dialog" className="mt-6 flex items-center justify-end gap-2.5">
          <button
            type="submit"
            value="cancel"
            autoFocus
            className="aera-btn-secondary cursor-pointer rounded-full px-5 py-2 text-xs font-medium transition hover:bg-[var(--bg-hover)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#F4F6FA]/30"
          >
            {cancelLabel}
          </button>
          <button
            type="submit"
            value="confirm"
            className="cursor-pointer rounded-full px-5 py-2 text-xs font-semibold transition hover:brightness-110 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#F4F6FA]/40"
            style={{
              background:
                tone === 'danger'
                  ? 'var(--status-danger)'
                  : tone === 'safe'
                    ? 'var(--c-pine)'
                    : 'var(--btn-primary-bg)',
              color: '#131A2B',
            }}
          >
            {confirmLabel}
          </button>
        </form>
      </div>
    </dialog>
  );
};
