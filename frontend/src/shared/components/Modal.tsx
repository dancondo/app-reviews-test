import { useEffect } from "react";
import { createPortal } from "react-dom";

interface ModalProps {
  open:     boolean;
  onClose:  () => void;
  title?:   string;
  children: React.ReactNode;
}

export function Modal({ open, onClose, title, children }: ModalProps) {
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") onClose(); };
    const prev = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    document.addEventListener("keydown", onKey);
    return () => {
      document.body.style.overflow = prev;
      document.removeEventListener("keydown", onKey);
    };
  }, [open, onClose]);

  if (!open) return null;

  return createPortal(
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-ink/60"
      onClick={onClose}
    >
      <div
        className="w-full max-w-md rounded-lg bg-light text-ink shadow-xl"
        onClick={(e) => e.stopPropagation()}
      >
        {title && (
          <header className="border-b border-ink/10 px-5 py-3">
            <h2 className="text-lg font-semibold">{title}</h2>
          </header>
        )}
        <div className="px-5 py-4">{children}</div>
      </div>
    </div>,
    document.body,
  );
}
