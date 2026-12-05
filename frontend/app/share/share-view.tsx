"use client";

import { useEffect, useState } from "react";
import { readShareSnapshot, type ShareSnapshot } from "../../lib/share-snapshot";
import s from "../reading/reading.module.css";

const labels = { reading: "読書中", paused: "サボり中", finished: "読了" } as const;

export default function ShareView() {
  const [snapshot, setSnapshot] = useState<ShareSnapshot | null | undefined>(undefined);
  const [revealed, setRevealed] = useState(false);

  useEffect(() => {
    const read = () => { setSnapshot(readShareSnapshot(window.location.hash)); setRevealed(false); };
    read();
    window.addEventListener("hashchange", read);
    return () => window.removeEventListener("hashchange", read);
  }, []);

  return <div className={s.stage}>
    <div className={s.shell}>
      <header className={s.header}>
        <a className={s.brand} href="/"><span className={s.brandMark}>T</span>Tsuzuri</a>
      </header>
      <main className={`${s.main} ${s.sharedPage}`}>
        {snapshot === undefined ? <p className={s.hint} role="status">共有リンクを読み込んでいます…</p> : snapshot === null ? <>
          <h1 className={s.title}>リンクを読み込めません</h1>
          <p className={s.subtitle}>URLを確認して、もう一度開いてください。</p>
          <a className={s.secondary} href="/">Tsuzuriを開く</a>
        </> : <>
          {snapshot.preview && <p className={s.sharedSample}>見本データの共有カード</p>}
          <h1 className={s.title}>読書の記録</h1>
          <article className={s.sharedPost} aria-label="共有された読書の記録">
            <div className={s.sharedCard}>
              <div className={s.sharedCover} aria-hidden="true"><span>{snapshot.title}</span></div>
              <div className={s.sharedBook}>
                <h2>{snapshot.title}</h2>
                <p>{labels[snapshot.status]}</p>
              </div>
            </div>
            {snapshot.createdAt && <time className={s.sharedTime} dateTime={snapshot.createdAt}>{new Date(snapshot.createdAt).toLocaleString("ja-JP", { year: "numeric", month: "numeric", day: "numeric", hour: "2-digit", minute: "2-digit" })}</time>}
            {snapshot.comment && (snapshot.containsSpoiler ? <>
              <button className={s.spoilerButton} type="button" aria-expanded={revealed} onClick={() => setRevealed(!revealed)}>{revealed ? "ひとことを隠す −" : "ネタバレを含むひとことを表示 ＋"}</button>
              {revealed && <p className={s.sharedComment}>{snapshot.comment}</p>}
            </> : <p className={s.sharedComment}>{snapshot.comment}</p>)}
          </article>
          <p className={s.sharedNote}>共有された時点の内容です。最新の記録とは連動せず、サーバーによる投稿内容の証明は行いません。</p>
          <a className={s.secondary} href="/">Tsuzuriを開く</a>
        </>}
      </main>
    </div>
  </div>;
}
