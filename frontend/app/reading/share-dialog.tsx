"use client";

import { useEffect, useId, useRef, useState } from "react";
import type { Post } from "../../lib/reading-api";
import { createShareUrl } from "../../lib/share-snapshot";
import s from "./reading.module.css";

type Props = { post: Post; preview: boolean; onClose: () => void };
const labels = { reading: "読書中", paused: "サボり中", finished: "読了" } as const;

export default function ShareDialog({ post, preview, onClose }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const opener = useRef<HTMLElement | null>(null);
  const urlInput = useRef<HTMLInputElement>(null);
  const titleId = useId();
  const detailId = useId();
  const [url, setUrl] = useState("");
  const [notice, setNotice] = useState("");
  const [canUseShare, setCanUseShare] = useState(false);

  useEffect(() => {
    if (document.activeElement instanceof HTMLElement) opener.current = document.activeElement;
    setUrl(createShareUrl(post, preview, window.location.origin));
    setCanUseShare(typeof navigator.share === "function");
    dialog.current?.showModal();
    return () => dialog.current?.close();
  }, [post, preview]);

  function close() {
    dialog.current?.close();
    onClose();
    opener.current?.focus({ preventScroll: true });
  }

  async function copy() {
    try {
      await navigator.clipboard.writeText(url);
      setNotice("リンクをコピーしました");
    } catch {
      urlInput.current?.focus();
      urlInput.current?.select();
      setNotice("自動でコピーできませんでした。選択されたリンクをコピーしてください");
    }
  }

  async function share() {
    try {
      await navigator.share({ title: "Tsuzuriの読書記録", url });
      setNotice("共有先を選択しました");
    } catch (error) {
      if (error instanceof DOMException && error.name === "AbortError") return;
      setNotice("共有画面を開けませんでした。リンクをコピーして送ってください");
    }
  }

  return <dialog ref={dialog} className={s.shareDialog} aria-labelledby={titleId} aria-describedby={detailId}
    onCancel={event => { event.preventDefault(); close(); }}>
    <div className={s.shareDialogHead}>
      <h2 id={titleId} className={s.sectionTitle}>読書の記録を共有</h2>
      <button className={s.secondary} type="button" onClick={close} aria-label="共有を閉じる">閉じる</button>
    </div>
    <div className={s.sharePreview}>
      <strong>{post.book.title}</strong>
      <span>{labels[post.status]}</span>
      {post.comment && <p>{post.containsSpoiler ? "ネタバレあり · " : ""}{post.comment}</p>}
    </div>
    <p id={detailId} className={s.hint}>リンクを知る人は、本のタイトル・状態・投稿時刻・ひとことを見られます。ネタバレ指定のひとことは、開くまで隠れます。アカウント情報は含めません。</p>
    {preview && <p className={s.hint}>これは見本データの共有カードです。</p>}
    <label className={s.shareLinkLabel}>共有リンク
      <input ref={urlInput} className={s.shareLink} type="text" value={url} readOnly onFocus={event => event.currentTarget.select()} />
    </label>
    <div className={s.shareActions}>
      <button className={s.primary} type="button" disabled={!url} onClick={() => void copy()}>リンクをコピー</button>
      {canUseShare && <button className={s.secondary} type="button" disabled={!url} onClick={() => void share()}>アプリで共有</button>}
    </div>
    {notice && <p className={s.shareResult} role="status">{notice}</p>}
  </dialog>;
}
