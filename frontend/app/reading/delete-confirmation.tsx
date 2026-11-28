import { useEffect, useId, useRef } from "react";
import s from "./reading.module.css";

type Props = {
  title: string;
  name: string;
  detail: string;
  pending: boolean;
  onCancel: () => void;
  onConfirm: () => void;
};

export default function DeleteConfirmation({ title, name, detail, pending, onCancel, onConfirm }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const opener = useRef<HTMLElement | null>(null);
  const titleId = useId();
  const detailId = useId();

  useEffect(() => {
    const modal = dialog.current;
    if (document.activeElement instanceof HTMLElement) opener.current = document.activeElement;
    modal?.showModal();
    return () => modal?.close();
  }, []);

  function cancel() {
    dialog.current?.close();
    onCancel();
    opener.current?.focus({ preventScroll: true });
  }

  return <dialog
    ref={dialog}
    className={s.deleteDialog}
    aria-labelledby={titleId}
    aria-describedby={detailId}
    aria-busy={pending}
    onCancel={event => {
      event.preventDefault();
      if (!pending) cancel();
    }}
  >
    <h2 id={titleId} className={s.sectionTitle}>{title}</h2>
    <p id={detailId}><strong>「{name}」</strong><span>{detail}</span></p>
    <div className={s.deleteDialogActions}>
      <button className={s.secondary} type="button" autoFocus disabled={pending} onClick={cancel}>キャンセル</button>
      <button className={s.deleteConfirm} type="button" disabled={pending} onClick={onConfirm}>{pending ? "削除しています…" : "削除する"}</button>
    </div>
  </dialog>;
}
