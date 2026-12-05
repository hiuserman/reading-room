"use client";

import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import type { User } from "oidc-client-ts";
import { api, ApiError, booksApiEnabled, deleteApiEnabled, readingApiEnabled, recordApiEnabled, shelvesApiEnabled, type Profile, type Shelf, type ShelfDetail } from "../../lib/reading-api";
import { authConfigured, getAuthManager, initializeAuth, login, logout } from "../auth/session";
import { createPreviewApi, previewProfile } from "./preview-api";
import Library from "./library";
import DeleteConfirmation from "./delete-confirmation";
import s from "./reading.module.css";

const count = (value: string) => Array.from(value).length;
const errorMessage = (error: unknown) => error instanceof ApiError ? error.message : "通信を完了できませんでした。時間をおいて、もう一度お試しください。";

function Back({ onClick, label, disabled = false }: { onClick: () => void; label: string; disabled?: boolean }) {
  return <button className={s.backButton} type="button" onClick={onClick} disabled={disabled}>
    <span aria-hidden="true">←</span> {label}
  </button>;
}

export default function ReadingApp({ preview = false }: { preview?: boolean }) {
  const [client] = useState(() => preview ? createPreviewApi() : api);
  const [user, setUser] = useState<User | null>(null);
  const [ready, setReady] = useState(preview || !authConfigured);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (preview || !authConfigured) return;
    let active = true;
    const auth = getAuthManager();
    const expired = () => {
      void auth.removeUser();
      if (active) { setUser(null); setError("ログインの有効期限が切れました。もう一度ログインしてください。読書記録の下書きはこのタブに残しています。"); }
    };
    auth.events.addAccessTokenExpired(expired);
    initializeAuth().then(value => { if (active) setUser(value); })
      .catch(() => { if (active) setError("ログインを完了できませんでした。もう一度お試しください。"); })
      .finally(() => { if (active) setReady(true); });
    return () => { active = false; auth.events.removeAccessTokenExpired(expired); };
  }, [preview]);

  async function signIn() {
    if (busy) return;
    setBusy(true); setError("");
    try { await login(); } catch { setError("ログイン画面を開けませんでした。通信状態を確認してください。"); setBusy(false); }
  }
  async function signOut() {
    if (busy) return;
    setBusy(true); setError("");
    try {
      if (user) {
        const prefixes = [`tsuzuri:draft:${user.profile.sub}:`, `tsuzuri:recent-posts:${user.profile.sub}:`];
        try { for (const key of Object.keys(sessionStorage)) if (prefixes.some(prefix => key.startsWith(prefix))) sessionStorage.removeItem(key); } catch { /* Storage can be disabled. */ }
      }
      await logout();
    } catch { setError("ログアウトを完了できませんでした。もう一度お試しください。"); setBusy(false); }
  }

  return <div className={s.stage}><div className={s.shell}>
    <header className={s.header}>
      <a className={s.brand} href={preview ? "/mock" : "/"} aria-label="Tsuzuri ホーム">Tsuzuri</a>
      {preview && <a className={s.textButton} href="/">本番へ</a>}
    </header>
    {preview && <div className={s.previewBanner}><strong>プレビュー</strong><span>見本のデータ。操作内容は保存されません。</span></div>}
    {!ready ? <main className={s.main}><p className={s.loading} role="status">あなたの本棚を開いています…</p></main> : preview || user ? <>
      {error && <p className={s.error} role="alert">{error}</p>}
      <ProfileGate key={preview ? "preview" : user!.profile.sub} client={client} userId={preview ? previewProfile.user_id : user!.profile.sub} preview={preview} busy={busy} onLogout={() => void signOut()} onLogin={() => void signIn()} />
    </> : <main className={s.main}>
      <h1 className={s.title}>本棚</h1>
      <section className={s.panel}>
        <h2 className={s.sectionTitle}>自分の本棚を開く</h2>
        <p className={s.subtitle}>ログインすると、本棚を作って本を登録できます。</p>
        {error && <p className={s.error} role="alert">{error}</p>}
        {authConfigured ? <>
          <div className={s.bottomActions}>
            <button className={s.primary} disabled={busy} onClick={() => void signIn()}>{busy ? "移動しています…" : "登録・ログイン"}</button>
          </div>
          <p className={s.hint}>新規登録はログイン画面の「Sign up」から。</p>
        </> : <p className={s.notice}>ログイン設定を確認してください。</p>}
      </section>
    </main>}
  </div></div>;
}

function ProfileGate({ client, userId, preview, busy, onLogout, onLogin }: { client: typeof api; userId: string; preview: boolean; busy: boolean; onLogout: () => void; onLogin: () => void }) {
  const [profile, setProfile] = useState<Profile | null>(preview ? previewProfile : null);
  const [phase, setPhase] = useState<"loading" | "missing" | "ready" | "error">(preview ? "ready" : "loading");
  const [name, setName] = useState("");
  const [error, setError] = useState("");
  const [unauthorized, setUnauthorized] = useState(false);
  const [saving, setSaving] = useState(false);
  const lock = useRef(false);
  const mounted = useRef(true);
  const request = useRef<AbortController | null>(null);

  const load = useCallback(async () => {
    request.current?.abort(); const controller = new AbortController(); request.current = controller;
    setPhase("loading"); setError(""); setUnauthorized(false);
    try {
      const value = await client.getProfile(controller.signal);
      if (controller.signal.aborted) return;
      if (value.user_id !== userId) throw new Error("Unexpected profile owner");
      setProfile(value); setPhase("ready");
    } catch (err) {
      if (controller.signal.aborted) return;
      if (err instanceof ApiError && err.code === "PROFILE_NOT_FOUND") setPhase("missing");
      else { setError(errorMessage(err)); setUnauthorized(err instanceof ApiError && err.status === 401); setPhase("error"); }
    }
  }, [client, userId]);

  useEffect(() => { mounted.current = true; if (!preview) void load(); return () => { mounted.current = false; request.current?.abort(); }; }, [load, preview]);

  async function register(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); if (lock.current) return;
    const trimmed = name.trim();
    if (count(trimmed) < 1 || count(trimmed) > 30) { setError("表示名は1〜30文字で入力してください。"); return; }
    lock.current = true; setSaving(true); setError("");
    try {
      const value = await client.createProfile(trimmed);
      if (!mounted.current) return;
      if (value.user_id !== userId) throw new Error("Unexpected profile owner");
      setProfile(value); setPhase("ready");
    } catch (err) {
      if (!mounted.current) return;
      setError(errorMessage(err));
      if (!(err instanceof ApiError && (err.status === 400 || err.status === 413))) { setPhase("error"); setUnauthorized(err instanceof ApiError && err.status === 401); }
    } finally { lock.current = false; if (mounted.current) setSaving(false); }
  }

  if (phase === "ready" && profile) return <ShelfHome client={client} profile={profile} preview={preview} busy={busy} onLogout={onLogout} onLogin={onLogin} />;
  return <main className={s.main}><section className={s.panel}>
    <h1 className={s.title}>プロフィール登録</h1>
    {phase === "loading" && <p className={s.loading} role="status">プロフィールを確認しています…</p>}
    {error && <p className={s.error} role="alert">{error}</p>}
    {phase === "missing" && <form className={s.form} noValidate onSubmit={register}><label className={s.field}>表示名<input autoComplete="nickname" value={name} onChange={event => setName(event.target.value)} disabled={saving} placeholder="本棚で呼ばれたい名前" aria-describedby="name-hint" required /></label><p id="name-hint" className={s.hint}>1〜30文字。メールアドレスではなく、好きな名前で。</p><button className={s.primary} disabled={saving}>{saving ? "登録しています…" : "この名前ではじめる"}</button></form>}
    {phase === "error" && <><button className={s.primary} onClick={unauthorized ? onLogin : () => void load()}>{unauthorized ? "ログインし直す" : "保存済みのプロフィールを確認"}</button><p className={s.hint}>保存途中で通信が切れた場合も、登録済みかを確認できます。</p></>}
    <button className={s.textButton} disabled={busy || saving} onClick={onLogout}>ログアウト</button>
  </section></main>;
}

function ShelfHome({ client, profile, preview, busy, onLogout, onLogin }: { client: typeof api; profile: Profile; preview: boolean; busy: boolean; onLogout: () => void; onLogin: () => void }) {
  const enabled = preview || shelvesApiEnabled;
  const booksEnabled = preview || booksApiEnabled;
  const readingEnabled = preview || readingApiEnabled;
  const recordEnabled = preview || recordApiEnabled;
  const [shelves, setShelves] = useState<Shelf[]>([]);
  const [shelf, setShelf] = useState<ShelfDetail | null>(null);
  const [screen, setScreen] = useState<"shelves" | "create" | "join" | "library" | "settings" | "account">("shelves");
  const [loading, setLoading] = useState(enabled);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [unauthorized, setUnauthorized] = useState(false);
  const [name, setName] = useState("");
  const [invite, setInvite] = useState("");
  const [notice, setNotice] = useState("");
  const [uncertain, setUncertain] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<Shelf | null>(null);
  const lock = useRef(false);
  const request = useRef<AbortController | null>(null);
  const mounted = useRef(true);
  const heading = useRef<HTMLHeadingElement>(null);
  const [bookView, setBookView] = useState<"books" | "feed" | "write" | "add">("books");
  const [bookCount, setBookCount] = useState<number | null>(null);
  const shelfDetails = useRef(new Map<string, ShelfDetail>());
  const previewOpened = useRef(false);
  const historySession = useRef("");
  const keepHistoryNotice = useRef(false);
  type Destination = { screen: typeof screen; shelfId: string | null; bookView: typeof bookView };

  function navigate(value: typeof screen, detail = shelf, view = bookView, replace = false) {
    const shelfId = value === "library" || value === "settings" ? detail?.shelfId ?? null : null;
    const next: Destination = { screen: value, shelfId, bookView: shelfId ? view : "books" };
    const current = history.state?.tsuzuri;
    const previous = current?.session === historySession.current ? current.previous : null;
    if (previous?.screen === next.screen && previous.shelfId === next.shelfId && previous.bookView === next.bookView) {
      keepHistoryNotice.current = replace;
      history.back();
      return;
    }
    const state = { ...history.state, tsuzuri: { session: historySession.current, destination: next, previous: replace ? previous : current?.destination } };
    if (replace) history.replaceState(state, "");
    else history.pushState(state, "");
    setError("");
    setNotice("");
    setUnauthorized(false);
    setScreen(value);
    setBookView(next.bookView);
    window.scrollTo({ top: 0 });
  }
  function backToShelves() {
    setShelf(null);
    navigate("shelves");
  }
  useEffect(() => {
    const session = crypto.randomUUID();
    historySession.current = session;
    history.replaceState({ ...history.state, tsuzuri: { session, destination: { screen: "shelves", shelfId: null, bookView: "books" } } }, "");
    function restore(event: PopStateEvent) {
      const state = event.state?.tsuzuri;
      const next: Destination | undefined = state?.session === session ? state.destination : undefined;
      const detail = next?.shelfId ? shelfDetails.current.get(next.shelfId) : null;
      setShelf(detail ?? null);
      setScreen(next && (!next.shelfId || detail) ? next.screen : "shelves");
      setBookView(detail && next ? next.bookView : "books");
      setDeleteTarget(null);
      setError("");
      if (!keepHistoryNotice.current) setNotice("");
      keepHistoryNotice.current = false;
      setUnauthorized(false);
      window.scrollTo({ top: 0 });
    }
    window.addEventListener("popstate", restore);
    return () => window.removeEventListener("popstate", restore);
  }, []);
  useEffect(() => { heading.current?.focus({ preventScroll: true }); }, [screen]);
  useEffect(() => { setBookCount(null); }, [shelf?.shelfId]);

  function fail(err: unknown) {
    setError(errorMessage(err));
    setUnauthorized(err instanceof ApiError && err.status === 401);
    if (err instanceof ApiError && (err.status === 401 || err.status === 403)) setShelf(null);
  }
  const loadShelves = useCallback(async (pendingDelete?: Shelf) => {
    if (!enabled) return;
    request.current?.abort(); const controller = new AbortController(); request.current = controller;
    setLoading(true); setError(""); setUnauthorized(false);
    try {
      const collected: Shelf[] = []; let cursor: string | undefined; const seen = new Set<string>();
      for (let step = 0; step < 100; step++) {
        const page = await client.listShelves(cursor, controller.signal); collected.push(...page.items);
        if (page.nextCursor === null) {
          if (!controller.signal.aborted) {
            setShelves(Array.from(new Map(collected.map(item => [item.shelfId, item])).values()));
            setUncertain(false);
            if (pendingDelete) {
              const present = collected.some(item => item.shelfId === pendingDelete.shelfId);
              setNotice(present ? `「${pendingDelete.name}」は一覧にあります。内容を確認してから操作してください。` : `「${pendingDelete.name}」は一覧からなくなりました。`);
            }
          }
          return;
        }
        if (seen.has(page.nextCursor)) throw new Error("Invalid pagination");
        seen.add(page.nextCursor); cursor = page.nextCursor;
      }
      throw new Error("Too many pages");
    } catch (err) { if (!controller.signal.aborted) { setError(errorMessage(err)); setUnauthorized(err instanceof ApiError && err.status === 401); setShelves([]); } }
    finally { if (!controller.signal.aborted) setLoading(false); }
  }, [client, enabled]);

  useEffect(() => { mounted.current = true; void loadShelves(); return () => { mounted.current = false; request.current?.abort(); }; }, [loadShelves]);

  useEffect(() => {
    if (!preview || loading || !shelves.length || previewOpened.current) return;
    previewOpened.current = true;
    void openShelf(shelves[0].shelfId, "feed");
  }, [preview, loading, shelves]);

  async function openShelf(id: string, initialView: "books" | "feed" = "books") {
    if (lock.current) return;
    lock.current = true; setLoading(true); setError("");
    request.current?.abort(); const controller = new AbortController(); request.current = controller;
    try {
      const value = await client.getShelf(id, controller.signal);
      if (!mounted.current || controller.signal.aborted) return;
      if (value.shelfId !== id) throw new ApiError(502, "INVALID_RESPONSE", "選択した本棚を確認できませんでした。もう一度開いてください。");
      shelfDetails.current.set(id, value);
      setShelf(value); navigate("library", value, initialView);
    } catch (err) { if (!controller.signal.aborted && mounted.current) fail(err); }
    finally { lock.current = false; if (mounted.current && !controller.signal.aborted) setLoading(false); }
  }

  async function saveShelf(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); if (lock.current || !enabled || uncertain) return;
    const joining = screen === "join";
    if (joining && !readingEnabled) return;
    const value = (joining ? invite : name).trim();
    if (!value || count(value) > (joining ? 256 : 60)) { setError(joining ? "招待コードを入力してください（256文字以内）。" : "本棚の名前は1〜60文字で入力してください。"); return; }
    lock.current = true; setSaving(true); setError("");
    try {
      const created = joining ? null : await client.createShelf(value);
      const result = created ?? await client.joinShelf(value);
      if (!mounted.current) return;
      setShelves(previous => [...previous.filter(item => item.shelfId !== result.shelfId), result]);
      setName(""); setInvite("");
      if (created) {
        shelfDetails.current.set(created.shelfId, created);
        setShelf(created);
        navigate("library", created, "books", true);
        setNotice("本棚を作りました。");
      } else {
        navigate("shelves");
        setNotice("本棚に参加しました。");
      }
    } catch (err) {
      if (!mounted.current) return;
      fail(err);
      if (!(err instanceof ApiError) || err.status === 0 || err.status >= 500) setUncertain(true);
    } finally { lock.current = false; if (mounted.current) setSaving(false); }
  }

  async function copyInvite() {
    try { await navigator.clipboard.writeText(shelf!.inviteCode!); setNotice("招待コードをコピーしました。"); }
    catch { setNotice("コードを選択してコピーしてください。"); }
  }

  async function deleteShelf() {
    if (!deleteTarget || lock.current || bookCount !== 0 || shelf?.role !== "owner" || shelf.shelfId !== deleteTarget.shelfId) return;
    lock.current = true;
    setSaving(true);
    setError("");
    setNotice("");
    try {
      await client.deleteShelf(deleteTarget.shelfId);
      if (!mounted.current) return;
      setShelves(previous => previous.filter(item => item.shelfId !== deleteTarget.shelfId));
      shelfDetails.current.delete(deleteTarget.shelfId);
      setShelf(null);
      navigate("shelves", null, "books", true);
      setNotice(`「${deleteTarget.name}」を削除しました。`);
    } catch (err) {
      if (!mounted.current) return;
      if (!(err instanceof ApiError) || err.status === 0 || err.status === 408 || err.status >= 500 || err.status === 404 || err.code === "SHELF_CHANGED") {
        setShelf(null);
        shelfDetails.current.delete(deleteTarget.shelfId);
        navigate("shelves", null, "books", true);
        setNotice(err instanceof ApiError && err.code === "SHELF_CHANGED" ? err.message : "最新の本棚一覧を読み込み、削除結果を確認します。");
        await loadShelves(deleteTarget);
      } else {
        if (err.code === "SHELF_NOT_EMPTY") setBookCount(null);
        setError(errorMessage(err));
        setUnauthorized(err.status === 401);
      }
    } finally {
      lock.current = false;
      if (mounted.current) { setSaving(false); setDeleteTarget(null); }
    }
  }

  const shelfDeletion = (preview || deleteApiEnabled) && shelf?.role === "owner" && <section className={s.deleteShelf}>
    <h2 className={s.sectionTitle}>本棚の削除</h2>
    {bookCount === 0 ? <>
      <p className={s.hint}>この本棚は空です。</p>
      <button className={s.deleteButton} type="button" disabled={saving} onClick={() => setDeleteTarget(shelf)}>本棚を削除</button>
    </> : <>
      <p className={s.hint}>{bookCount === null ? "本の一覧を読み込み、空の本棚であることを確認してください。" : "本が " + bookCount + " 冊あるため削除できません。"}</p>
      {booksEnabled && <button className={s.secondary} type="button" onClick={() => navigate("library", shelf, "books")}>本の一覧へ</button>}
    </>}
  </section>;
  const deletionDialog = deleteTarget && <DeleteConfirmation
    title="本棚を削除しますか？"
    name={deleteTarget.name}
    detail={shelves.some(item => item.shelfId !== deleteTarget.shelfId && item.name === deleteTarget.name) ? `ID ${deleteTarget.shelfId.slice(0, 8)}。削除した本棚は元に戻せません。` : "削除した本棚は元に戻せません。"}
    pending={saving}
    onCancel={() => setDeleteTarget(null)}
    onConfirm={() => void deleteShelf()}
  />;
  const screenError = error && <div className={s.error} role="alert">
    <p>{error}</p>
    {unauthorized && <button className={s.secondary} onClick={onLogin}>ログインし直す</button>}
  </div>;

  function memberList(detail: ShelfDetail) {
    if (!detail.members.length) return <p className={s.availability}>表示できるメンバーがいません。</p>;
    return <ul className={s.shelfList}>
      {detail.members.map(member => <li className={s.memberRow} key={member.userId}>
        <span className={s.avatar} aria-hidden="true">{Array.from(member.displayName)[0]}</span>
        <span>{member.displayName}</span>
        {member.userId === profile.user_id && <small>自分</small>}
      </li>)}
    </ul>;
  }

  if (shelf && (screen === "library" || screen === "settings")) {
    const inSettings = screen === "settings";
    return <>
      <div hidden={inSettings}>
        <header className={s.shelfHeader}>
          <div className={s.shelfToolbar}>
            <Back label="本棚一覧" onClick={backToShelves} />
            <button className={s.secondary} type="button" onClick={() => navigate("settings")}>本棚の設定</button>
          </div>
          <h1 className={s.title} ref={inSettings ? undefined : heading} tabIndex={-1}>{shelf.name}</h1>
          {notice && <p className={s.notice} role="status">{notice}</p>}
        </header>
        {booksEnabled ? <Library
          key={shelf.shelfId}
          client={client}
          profile={profile}
          shelf={shelf}
          preview={preview}
          readingEnabled={readingEnabled}
          recordEnabled={recordEnabled}
          onShelves={backToShelves}
          view={bookView}
          onView={(view, replace) => navigate("library", shelf, view, replace)}
          onBookCount={setBookCount}
        /> : <main className={s.main}>
          <div className={s.comingSoon} role="status">提供予定</div>
        </main>}
      </div>
      {inSettings && <main className={s.main}>
        <Back label="本棚へ戻る" disabled={saving} onClick={() => navigate("library")} />
        <h1 className={s.title} ref={heading} tabIndex={-1}>本棚の設定</h1>
        <section className={s.panel}>
          <h2 className={s.sectionTitle}>{shelf.name}</h2>
          {shelves.some(item => item.shelfId !== shelf.shelfId && item.name === shelf.name) &&
            <p className={s.hint}>ID {shelf.shelfId.slice(0, 8)}</p>}
        </section>
        <section className={s.settingsGroup}>
          <h2 className={s.sectionTitle}>メンバー <span className={s.badge}>{shelf.members.length}人</span></h2>
          {memberList(shelf)}
        </section>
        <section className={s.settingsGroup}>
          <h2 className={s.sectionTitle}>招待</h2>
          {!readingEnabled ? <p className={s.hint}>提供予定</p> : shelf.inviteCode ? <>
            <p className={s.hint}>このコードを、一緒に読みたい人に共有できます。</p>
            <code className={s.inviteCode}>{shelf.inviteCode}</code>
            <button className={s.secondary} onClick={() => void copyInvite()}>招待コードをコピー</button>
          </> : <p className={s.hint}>この本棚の招待コードはオーナーに確認してください。</p>}
        </section>
        {screenError}
        {shelfDeletion}
        {notice && <p className={s.notice} role="status">{notice}</p>}
        {deletionDialog}
      </main>}
    </>;
  }

  const nameCounts = new Map<string, number>();
  for (const item of shelves) nameCounts.set(item.name, (nameCounts.get(item.name) ?? 0) + 1);

  return <main className={s.main}>
    {screen !== "shelves" && <Back label="本棚一覧" disabled={saving} onClick={backToShelves} />}
    {screen === "shelves" && <>
      <div className={s.sectionHeading}>
        <h1 className={s.title} ref={heading} tabIndex={-1}>本棚一覧</h1>
        <button className={s.secondary} disabled={loading} onClick={() => navigate("account")}>プロフィール</button>
      </div>
      {screenError}
      {notice && <p className={s.notice} role="status">{notice}</p>}
      {!enabled ? <section className={s.comingSoon} role="status">提供予定</section> : <>
        <div className={s.shelfActions}>
          <button className={s.primary} disabled={loading || saving} onClick={() => navigate("create")}>＋ 本棚を作る</button>
          <button className={s.textButton} disabled={loading || saving} onClick={() => void loadShelves()}>一覧を更新</button>
        </div>
        {loading && <p className={s.loading} role="status">本棚を読み込んでいます…</p>}
        {!loading && !shelves.length && !error && <div className={s.empty}><h2 className={s.sectionTitle}>本棚がありません</h2><p>最初の本棚を作ってみましょう。</p></div>}
        {!!shelves.length && <ul className={s.shelfList}>{shelves.map(item => <li key={item.shelfId}>
          <button className={s.optionCard} disabled={loading || saving} onClick={() => void openShelf(item.shelfId, readingEnabled ? "feed" : "books")}>
            <span className={s.shelfIcon} aria-hidden="true">▤</span>
            <span className={s.shelfItemText}><strong>{item.name}</strong>{(nameCounts.get(item.name) ?? 0) > 1 && <small>ID {item.shelfId.slice(0, 8)}</small>}</span>
            <span aria-hidden="true">›</span>
          </button>
        </li>)}</ul>}
        <div className={s.joinAction}>
          <button className={s.secondary} type="button" disabled={loading || saving} onClick={() => navigate("join")}>招待コードで参加{!readingEnabled && <span className={s.badge}>準備中</span>}</button>
        </div>
      </>}
    </>}
    {screen === "join" && !readingEnabled ? <section className={s.comingSoon} role="status"><h1 ref={heading} tabIndex={-1}>提供予定</h1></section> : (screen === "create" || screen === "join") && <section className={s.panel}>
      <h1 className={s.title} ref={heading} tabIndex={-1}>{screen === "create" ? "新しい本棚" : "本棚に参加"}</h1>
      {screen === "join" && <p className={s.subtitle}>本棚を作った人から、招待コードを受け取ってください。</p>}
      {preview && screen === "join" && <p className={s.hint}>見本の招待コード：TSUZURI</p>}
      <form className={s.form} noValidate onSubmit={saveShelf}>
        {screen === "create" ? <label className={s.field}>本棚の名前<input value={name} onChange={event => setName(event.target.value)} disabled={saving || uncertain} placeholder="いつもの本棚" required /><span className={s.hint}>1〜60文字</span></label> : <label className={s.field}>招待コード<input value={invite} onChange={event => setInvite(event.target.value)} disabled={saving || uncertain} autoComplete="off" spellCheck={false} autoCapitalize="none" placeholder="受け取ったコード" required /></label>}
        <button className={s.primary} disabled={saving || uncertain || !enabled}>{saving ? "保存しています…" : screen === "create" ? "本棚を作る" : "この本棚に参加する"}</button>
      </form>
      {uncertain && <div className={s.notice}><p>操作が完了した可能性があります。再送する前に、本棚一覧で結果を確認してください。</p><button className={s.secondary} onClick={() => { navigate("shelves"); void loadShelves(); }}>本棚一覧を確認</button></div>}
      {screenError}
    </section>}
    {screen === "account" && <section>
      <h1 className={s.title} ref={heading} tabIndex={-1}>プロフィール</h1>
      <div className={s.profileCard}>
        <span className={s.avatar} aria-hidden="true">{Array.from(profile.display_name)[0]}</span>
        <span><small>表示名</small><strong>{profile.display_name}</strong></span>
      </div>
      {preview ? <a className={s.secondary} href="/">見本を閉じてログインへ</a> : <button className={s.secondary} disabled={busy} onClick={onLogout}>{busy ? "ログアウトしています…" : "ログアウト"}</button>}
    </section>}
  </main>;
}
