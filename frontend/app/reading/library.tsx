"use client";

import { useCallback, useEffect, useRef, useState, type CSSProperties, type FormEvent } from "react";
import { ApiError, deleteApiEnabled, isPost, type api, type Book, type Page, type Post, type PostInput, type Profile, type ReadingRecord, type ReadingStatus, type ShelfDetail } from "../../lib/reading-api";
import { login } from "../auth/session";
import DeleteConfirmation from "./delete-confirmation";
import ShareDialog from "./share-dialog";
import s from "./reading.module.css";

type Tab = "feed" | "write" | "books";
type Props = {
  client: typeof api;
  profile: Profile;
  shelf: ShelfDetail;
  preview: boolean;
  readingEnabled: boolean;
  recordEnabled: boolean;
  onShelves: () => void;
  view: Tab | "add";
  onView: (view: Tab | "add", replace?: boolean) => void;
  onBookCount: (count: number | null) => void;
};
type Draft = { bookId: string; status: ReadingStatus; comment: string; spoiler: boolean; version: number };
type Attempt = { key: string; input: PostInput };
const blank: Draft = { bookId: "", status: "reading", comment: "", spoiler: false, version: 0 };
const labels: Record<ReadingStatus, string> = { reading: "読書中", paused: "サボり中", finished: "読了" };
const length = (value: string) => Array.from(value).length;
const message = (error: unknown) => error instanceof ApiError ? error.message : "通信を完了できませんでした。時間をおいてもう一度お試しください。";
const palette = ["#78614d", "#6d7d6a", "#646a83", "#986c56", "#9a875f"];
const color = (id: string) => palette[Array.from(id).reduce((sum, ch) => sum + ch.charCodeAt(0), 0) % palette.length];
const recentPostsKey = (userId: string, shelfId: string) => `tsuzuri:recent-posts:${userId}:${shelfId}`;
const recentPosts = (items: Post[]) => Array.from(new Map(items.map(post => [post.postId, post])).values()).sort((a, b) => b.createdAt.localeCompare(a.createdAt)).slice(0, 6);

function readRecentPosts(key: string, userId: string, shelfId: string): Post[] {
  try {
    const value = sessionStorage.getItem(key);
    if (!value || value.length > 24000) return [];
    const parsed: unknown = JSON.parse(value);
    if (!Array.isArray(parsed)) return [];
    return recentPosts(parsed.filter(post => isPost(post) && post.shelfId === shelfId && post.userId === userId));
  } catch { return []; }
}

function saveRecentPosts(key: string, posts: Post[]) {
  try { sessionStorage.setItem(key, JSON.stringify(posts)); } catch { /* Storage can be unavailable. */ }
}

function Icon({ name }: { name: Tab | "arrow" }) {
  return <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    {name === "feed" ? <><rect x="4" y="3" width="16" height="7" rx="2" /><rect x="4" y="14" width="16" height="7" rx="2" /></> : name === "books" ? <path d="M3 4h6v16H3zM12 5l6-1 3 15-6 1zM6 8v6" /> : name === "arrow" ? <path d="m9 5 7 7-7 7" /> : <path d="m4 16 12-12 4 4L8 20H4zM14 6l4 4" />}
  </svg>;
}

function Cover({ book, small = false }: { book: Pick<Book, "bookId" | "title" | "authors">; small?: boolean }) {
  return <div className={`${s.cover} ${small ? s.coverSmall : ""}`} style={{ "--book-color": color(book.bookId) } as CSSProperties} aria-hidden="true">
    <span className={s.coverTitle}>{book.title}</span>
  </div>;
}

function PostCard({ post, own, onShare }: { post: Post; own: boolean; onShare: () => void }) {
  const [revealed, setRevealed] = useState(false);
  const date = new Date(post.createdAt);
  return <article className={s.postCard} aria-label={`${post.user.displayName}の読書記録`}>
    <header className={s.postTop}>
      <span className={s.person}><span className={s.avatar} aria-hidden="true">{Array.from(post.user.displayName)[0]}</span><span>{post.user.displayName}{own && <small>自分</small>}</span></span>
      <span className={s.date}>{date.toLocaleDateString("ja-JP", { month: "numeric", day: "numeric" })}</span>
    </header>
    <div className={s.postScene}>
      <div className={s.postDetails}>
        <span className={s.postSceneLabel}>{post.status === "finished" ? "読み終えた本" : post.status === "paused" ? "ひと休み中の本" : "いま読んでいる本"}</span>
        <h2 className={s.postBook}>{post.book.title}</h2>
        {post.book.authors.length > 0 && <p className={s.postAuthors}>{post.book.authors.join("・")}</p>}
        <time className={s.postTime} dateTime={post.createdAt}>{date.toLocaleTimeString("ja-JP", { hour: "2-digit", minute: "2-digit" })}</time>
      </div>
      <Cover book={post.book} />
    </div>
    <div className={s.postBody}>
      <p className={s.progress}><span className={s.statusDot} />{labels[post.status]}</p>
      {post.containsSpoiler && post.comment ? <><button className={s.spoilerButton} type="button" aria-expanded={revealed} onClick={() => setRevealed(!revealed)}>{revealed ? "ひとことを隠す −" : "ネタバレを含むひとこと ＋"}</button>{revealed && <p className={s.comment}>{post.comment}</p>}</> : post.comment && <p className={s.comment}>{post.comment}</p>}
    </div>
    {own && <div className={s.postActions}><button className={s.secondary} type="button" onClick={onShare} aria-label={`「${post.book.title}」の読書状況を共有`}>共有</button></div>}
  </article>;
}

async function everyPage<T>(get: (cursor?: string | null) => Promise<Page<T>>): Promise<T[]> {
  const items: T[] = [];
  const seen = new Set<string>();
  let cursor: string | null = null;
  for (let page = 0; page < 100; page++) {
    const result = await get(cursor);
    items.push(...result.items);
    if (result.nextCursor === null) return items;
    if (seen.has(result.nextCursor)) break;
    seen.add(result.nextCursor); cursor = result.nextCursor;
  }
  throw new ApiError(502, "PAGING_ERROR", "すべての本を読み込めませんでした。時間をおいて再読み込みしてください。");
}

function restore(value: string | null): { draft: Draft; attempt: Attempt | null } | null {
  try {
    if (!value) return null;
    const saved = JSON.parse(value);
    const d = saved.draft;
    if (!d || typeof d.bookId !== "string" || !Object.hasOwn(labels, d.status) || typeof d.comment !== "string" || typeof d.spoiler !== "boolean" || !Number.isSafeInteger(d.version) || d.version < 0) return null;
    const a = saved.attempt;
    if (a) {
      const i = a.input;
      if (typeof a.key !== "string" || !a.key || !i || typeof i.bookId !== "string" || !Object.hasOwn(labels, i.status) || typeof i.comment !== "string" || typeof i.containsSpoiler !== "boolean" || !Number.isSafeInteger(i.expectedVersion) || i.expectedVersion < 0 || Object.keys(i).some(key => !["bookId", "status", "comment", "containsSpoiler", "expectedVersion"].includes(key))) return null;
    }
    const draft: Draft = { bookId: d.bookId, status: d.status, comment: d.comment, spoiler: d.spoiler, version: d.version };
    return { draft, attempt: a ?? null };
  } catch { return null; }
}

export default function Library({ client, profile, shelf, preview, readingEnabled, recordEnabled, onShelves, view, onView, onBookCount }: Props) {
  const adding = view === "add";
  const tab = adding ? "books" : view;
  const [books, setBooks] = useState<Book[]>([]);
  const [posts, setPosts] = useState<Post[]>([]);
  const [records, setRecords] = useState<ReadingRecord[]>([]);
  const [loading, setLoading] = useState(true);
  const [loaded, setLoaded] = useState(false);
  const [error, setError] = useState("");
  const [errorStatus, setErrorStatus] = useState(0);
  const [notice, setNotice] = useState("");
  const [draft, setDraft] = useState<Draft>(blank);
  const [attempt, setAttempt] = useState<Attempt | null>(null);
  const [draftReady, setDraftReady] = useState(false);
  const [posting, setPosting] = useState(false);
  const [conflict, setConflict] = useState(false);
  const [query, setQuery] = useState("");
  const [bookTitle, setBookTitle] = useState("");
  const [titleError, setTitleError] = useState("");
  const [authors, setAuthors] = useState("");
  const [bookBusy, setBookBusy] = useState(false);
  const [bookUncertain, setBookUncertain] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<Book | null>(null);
  const [shareTarget, setShareTarget] = useState<Post | null>(null);
  const [unverifiedDeletion, setUnverifiedDeletion] = useState(false);
  const heading = useRef<HTMLHeadingElement>(null);
  const titleInput = useRef<HTMLInputElement>(null);
  const menu = useRef<HTMLElement>(null);
  const mounted = useRef(true);
  const request = useRef<AbortController | null>(null);
  const postLock = useRef(false);
  const bookLock = useRef(false);
  const deletionToCheck = useRef<string | null>(null);
  const storageKey = `tsuzuri:draft:${profile.user_id}:${shelf.shelfId}`;
  const postsKey = recentPostsKey(profile.user_id, shelf.shelfId);

  useEffect(() => {
    mounted.current = true;
    if (!preview && recordEnabled) {
      try { const saved = restore(sessionStorage.getItem(storageKey)); if (saved) { setDraft(saved.draft); setAttempt(saved.attempt); if (saved.attempt) { onView("write", true); setNotice("送信結果が未確認の記録があります。同じ内容で再確認できます。"); } } } catch { /* Storage can be unavailable. */ }
    }
    setDraftReady(true);
    return () => { mounted.current = false; request.current?.abort(); };
  }, [preview, recordEnabled, storageKey]);

  useEffect(() => {
    if (!draftReady || preview || !recordEnabled) return;
    try { sessionStorage.setItem(storageKey, JSON.stringify({ draft, attempt })); } catch { /* In-memory editing still works. */ }
  }, [attempt, draft, draftReady, preview, recordEnabled, storageKey]);

  const load = useCallback(async () => {
    request.current?.abort(); const controller = new AbortController(); request.current = controller;
    setLoading(true); setError(""); setErrorStatus(0);
    try {
      const [allBooks, allReading, recent] = await Promise.all([
        everyPage(cursor => client.listBooks(shelf.shelfId, cursor, controller.signal)),
        recordEnabled ? everyPage(cursor => client.listReading(shelf.shelfId, cursor, controller.signal)) : Promise.resolve([]),
        readingEnabled ? client.listPosts(shelf.shelfId, undefined, controller.signal) : Promise.resolve({ items: [] }),
      ]);
      if (!mounted.current || request.current !== controller || controller.signal.aborted) return;
      if (allBooks.some(book => book.shelfId !== shelf.shelfId) || allReading.some(record => record.shelfId !== shelf.shelfId || record.userId !== profile.user_id) || recent.items.some(post => post.shelfId !== shelf.shelfId)) throw new ApiError(502, "INVALID_RESPONSE", "本棚の情報を確認できませんでした。もう一度読み込んでください。");
      setBooks(Array.from(new Map(allBooks.map(book => [book.bookId, book])).values()));
      setRecords(allReading);
      setPosts(recentPosts(readingEnabled ? recent.items : preview ? [] : readRecentPosts(postsKey, profile.user_id, shelf.shelfId)));
      setLoaded(true);
      const deletedId = deletionToCheck.current;
      deletionToCheck.current = null;
      setUnverifiedDeletion(false);
      const stillListed = deletedId && allBooks.some(book => book.bookId === deletedId);
      if (deletedId) setNotice(stillListed ? "選んだ本は一覧にあります。内容を確認してから操作してください。" : "選んだ本は一覧からなくなりました。");
      if (recordEnabled) setDraft(previous => {
        if (deletedId && previous.bookId === deletedId && !stillListed) return blank;
        if (previous.bookId || !allBooks.length) return previous;
        const first = allBooks[0]; const record = allReading.find(value => value.bookId === first.bookId);
        return { ...previous, bookId: first.bookId, status: record?.status ?? "reading", version: record?.version ?? 0 };
      });
    } catch (err) {
      if (!mounted.current || request.current !== controller || controller.signal.aborted) return;
      setError(message(err)); setErrorStatus(err instanceof ApiError ? err.status : 0);
      if (err instanceof ApiError && (err.status === 401 || err.status === 403)) { setBooks([]); setPosts([]); setRecords([]); setLoaded(false); }
    } finally { if (mounted.current && request.current === controller) { request.current = null; setLoading(false); } }
  }, [client, profile.user_id, readingEnabled, recordEnabled, preview, postsKey, shelf.shelfId]);
  useEffect(() => { void load(); return () => { request.current?.abort(); request.current = null; }; }, [load]);

  useEffect(() => {
    onBookCount(loaded && !loading && !bookBusy && !bookUncertain && !unverifiedDeletion && !errorStatus ? books.length : null);
  }, [books.length, loaded, loading, bookBusy, bookUncertain, unverifiedDeletion, errorStatus, onBookCount]);
  useEffect(() => { heading.current?.focus({ preventScroll: true }); }, [view]);

  function navigate(next: Tab) {
    if (view !== next) onView(next);
    setNotice("");
  }
  function openBookForm() {
    setError("");
    setNotice("");
    setTitleError("");
    onView("add");
  }
  function closeBookForm(saved = false) {
    onView("books", saved);
    setError("");
    setTitleError("");
  }
  function selectBook(id: string) {
    if (attempt || posting || conflict) return;
    const record = records.find(item => item.bookId === id);
    setDraft(previous => ({ ...previous, bookId: id, status: record?.status ?? "reading", version: record?.version ?? 0 }));
  }
  function writeBook(id: string) { selectBook(id); navigate("write"); }
  function showError(err: unknown) { setError(message(err)); setErrorStatus(err instanceof ApiError ? err.status : 0); if (err instanceof ApiError && err.status === 403) { setBooks([]); setPosts([]); setRecords([]); setLoaded(false); } }

  async function submitPost(event?: FormEvent) {
    event?.preventDefault();
    if (!recordEnabled || postLock.current || conflict || !loaded) return;
    if (!attempt && (!books.some(book => book.bookId === draft.bookId) || length(draft.comment) > 200)) { setError("本を選び、ひとことは200文字以内で入力してください。"); return; }
    const sent = attempt ?? { key: crypto.randomUUID(), input: { bookId: draft.bookId, status: draft.status, comment: draft.comment.trim(), containsSpoiler: draft.spoiler && draft.comment.trim() !== "", expectedVersion: draft.version } };
    postLock.current = true; setPosting(true); setAttempt(sent); setError(""); setErrorStatus(0);
    // Persist before the network request; a navigation can happen before React's effect.
    if (!preview) { try { sessionStorage.setItem(storageKey, JSON.stringify({ draft, attempt: sent })); } catch { /* Optional draft storage. */ } }
    try {
      const result = await client.createPost(shelf.shelfId, sent.input, sent.key);
      if (!mounted.current) return;
      if (result.post.bookId !== sent.input.bookId || result.post.userId !== profile.user_id || result.post.status !== sent.input.status || result.post.comment !== sent.input.comment || result.post.containsSpoiler !== sent.input.containsSpoiler) {
        throw new ApiError(502, "INVALID_RESPONSE", "保存結果を確認できませんでした。本の記録を確認してから操作してください。");
      }
      const book = books.find(value => value.bookId === result.post.bookId);
      if (!book) throw new ApiError(502, "INVALID_RESPONSE", "記録した本を確認できませんでした。本棚を更新してください。");
      const post: Post = {
        ...result.post,
        book: { bookId: book.bookId, title: book.title, authors: book.authors, coverUrl: book.coverUrl },
        user: { userId: profile.user_id, displayName: profile.display_name },
      };
      const nextPosts = recentPosts([post, ...posts]);
      if (!preview && !readingEnabled) saveRecentPosts(postsKey, nextPosts);
      setPosts(nextPosts);
      setRecords(previous => [...previous.filter(record => record.bookId !== result.readingRecord.bookId), result.readingRecord]);
      setDraft(previous => ({ ...previous, comment: "", spoiler: false, version: result.readingRecord.version }));
      setAttempt(null); navigate("feed"); setNotice(preview ? "見本に記録しました。再読み込みでリセットされます。" : "記録しました。共有リンクをコピーできます。");
      if (!readingEnabled) setShareTarget(post);
    } catch (err) {
      if (!mounted.current) return;
      showError(err);
      if (err instanceof ApiError && err.status >= 400 && err.status < 500 && err.status !== 408 && err.status !== 429) {
        if (err.status === 409) { setConflict(true); }
        // A rejected request has no uncertain commit. Input is retained for correction.
        setAttempt(null);
      }
    } finally { postLock.current = false; if (mounted.current) setPosting(false); }
  }

  async function confirmLatest() {
    if (postLock.current) return;
    postLock.current = true; setPosting(true);
    try {
      const latest = await everyPage(cursor => client.listReading(shelf.shelfId, cursor));
      if (!mounted.current) return;
      const record = latest.find(value => value.bookId === draft.bookId && value.userId === profile.user_id);
      setRecords(latest); setDraft(previous => ({ ...previous, version: record?.version ?? 0 }));
      setConflict(false); setError(""); setErrorStatus(0); setNotice(`最新の記録は${record ? labels[record.status] : "未記録"}です。入力内容を確認して、あらためて記録してください。`);
    } catch (err) { if (mounted.current) showError(err); }
    finally { postLock.current = false; if (mounted.current) setPosting(false); }
  }

  async function addBook(event: FormEvent) {
    event.preventDefault(); if (bookLock.current || bookUncertain) return;
    const title = bookTitle.trim(); const names = authors.split(/\r?\n/).map(value => value.trim()).filter(Boolean);
    if (!title || length(title) > 200) {
      setTitleError(title ? "タイトルは200文字以内で入力してください。" : "タイトルを入力してください。");
      titleInput.current?.focus();
      return;
    }
    if (names.length > 10 || names.some(name => length(name) > 100)) { setError("著者は1人100文字以内・10人までで入力してください。"); return; }
    bookLock.current = true; setBookBusy(true); setError(""); setErrorStatus(0);
    try {
      const book = await client.createBook(shelf.shelfId, { title, authors: names });
      if (!mounted.current) return;
      if (book.shelfId !== shelf.shelfId) throw new ApiError(502, "INVALID_RESPONSE", "保存先を確認できませんでした。一覧を更新してください。");
      setBooks(previous => [book, ...previous.filter(item => item.bookId !== book.bookId)]);
      closeBookForm(true);
      setBookTitle(""); setAuthors(""); setQuery("");
      if (recordEnabled) selectBook(book.bookId);
      setNotice("「" + book.title + "」を追加しました。");
    } catch (err) {
      if (!mounted.current) return;
      showError(err); if (!(err instanceof ApiError) || err.status === 0 || err.status >= 500 || err.status === 408) setBookUncertain(true);
    } finally { bookLock.current = false; if (mounted.current) setBookBusy(false); }
  }

  function canDeleteBook(book: Book) {
    return (preview || deleteApiEnabled) && (shelf.role === "owner" || book.addedBy === profile.user_id);
  }

  async function deleteBook() {
    if (!deleteTarget || bookLock.current || loading || unverifiedDeletion || posting || attempt || conflict || !canDeleteBook(deleteTarget)) return;
    bookLock.current = true;
    setBookBusy(true);
    setError("");
    setErrorStatus(0);
    setNotice("");
    try {
      await client.deleteBook(shelf.shelfId, deleteTarget.bookId);
      if (!mounted.current) return;
      setBooks(previous => previous.filter(book => book.bookId !== deleteTarget.bookId));
      setDraft(previous => previous.bookId === deleteTarget.bookId ? blank : previous);
      setNotice(`「${deleteTarget.title}」を削除しました。`);
    } catch (err) {
      if (!mounted.current) return;
      if (!(err instanceof ApiError) || err.status === 0 || err.status === 408 || err.status >= 500 || err.status === 404 || err.status === 409) {
        deletionToCheck.current = deleteTarget.bookId;
        setUnverifiedDeletion(true);
        setNotice("最新の本の一覧を確認してから操作してください。");
        await load();
      } else {
        setError(message(err));
        if (err.status === 401) setErrorStatus(401);
      }
    } finally {
      bookLock.current = false;
      if (mounted.current) {
        setBookBusy(false);
        setDeleteTarget(null);
        requestAnimationFrame(() => heading.current?.focus({ preventScroll: true }));
      }
    }
  }

  const filtered = books.filter(book => `${book.title} ${book.authors.join(" ")}`.toLocaleLowerCase().includes(query.trim().toLocaleLowerCase()));
  const selected = books.find(book => book.bookId === draft.bookId);
  const unavailable = !loaded || errorStatus === 401 || errorStatus === 403;
  const locked = posting || !!attempt || conflict;
  const titles = { feed: readingEnabled ? "みんなのログ" : posts.length ? "今回の記録" : "ログ", write: "読書を記録", books: adding ? "本を追加" : "本棚の本" };
  const addFormOpen = tab === "books" && adding;
  const showTabs = !addFormOpen;

  return <><main className={showTabs ? s.main + " " + s.withTabs : s.main} onFocusCapture={event => {
    const boundary = menu.current?.getBoundingClientRect().top;
    const target = event.target;
    if (boundary !== undefined && target.getBoundingClientRect().bottom > boundary) {
      requestAnimationFrame(() => target.scrollIntoView({ block: "center", inline: "nearest" }));
    }
  }}>
    {addFormOpen && <button className={s.backButton} type="button" disabled={bookBusy} onClick={() => closeBookForm()}>
      <span aria-hidden="true">←</span> 本の一覧へ
    </button>}
    <div className={s.sectionHeading}>
      <h2 className={s.sectionTitle} ref={heading} tabIndex={-1}>{titles[tab]}</h2>
      {tab === "books" && !adding && !unavailable &&
        <button className={s.primary} type="button" disabled={bookBusy} onClick={openBookForm}>＋ 本を追加</button>}
      {tab === "feed" && recordEnabled && <button className={s.primary} type="button" disabled={loading || posting || bookBusy} onClick={() => navigate("write")}>＋ 記録する</button>}
    </div>
    {tab === "feed" && readingEnabled && !unavailable && <div className={s.feedLead}>
      <p>{shelf.members.length}人の本棚で、いま読んでいる本を共有</p>
      <button className={s.textButton} type="button" disabled={loading || posting || bookBusy} onClick={() => void load()}>更新</button>
    </div>}
    {tab === "feed" && !readingEnabled && posts.length > 0 && <p className={s.hint}>このタブで保存した直近6件です。別のタブや端末での投稿履歴は、一覧APIの公開後に表示できます。</p>}
    {notice && <p className={s.notice} role="status">{notice}</p>}
    {error && <div className={s.error} role="alert"><p>{error}</p>{errorStatus === 401 ? <button className={s.secondary} onClick={() => void login().catch(showError)}>ログインし直す</button> : errorStatus === 403 ? <button className={s.secondary} onClick={onShelves}>本棚を選び直す</button> : !loaded && <button className={s.secondary} disabled={loading} onClick={() => void load()}>もう一度読み込む</button>}</div>}
    {loading && <p className={s.loading} role="status">本棚を読み込んでいます…</p>}
    {!readingEnabled && tab === "feed" && !posts.length && <section className={s.comingSoon} role="status">提供予定</section>}
    {!recordEnabled && tab === "write" && <section className={s.comingSoon} role="status">提供予定</section>}
    {(readingEnabled || posts.length > 0) && !unavailable && tab === "feed" && <>
      <div className={s.feed}>{posts.map(post => <PostCard key={post.postId} post={post} own={post.userId === profile.user_id} onShare={() => setShareTarget(post)} />)}</div>
      {readingEnabled && !posts.length && <div className={s.empty}><h2>まだ読書ログがありません</h2><button className={s.primary} onClick={() => books.length ? navigate("write") : openBookForm()}>{books.length ? "記録する" : "本を追加する"}</button></div>}
    </>}
    {recordEnabled && !unavailable && tab === "write" && <section className={s.compose}>
      {!books.length ? <div className={s.empty}><h2>記録する本を追加してください</h2><button className={s.primary} onClick={openBookForm}>本を追加する</button></div> : <form className={s.form} onSubmit={submitPost} noValidate>
        <div className={s.selectedBook}>{selected && <Cover book={selected} small />}<label className={s.field}>記録する本<select value={draft.bookId} disabled={locked} onChange={event => selectBook(event.target.value)}>{!selected && <option value="">本を選んでください</option>}{books.map(book => <option value={book.bookId} key={book.bookId}>{book.title}</option>)}</select><span className={s.hint}>{selected?.authors.join("・") || "著者未設定"}</span></label></div>
        <fieldset className={s.field} disabled={locked}><legend>いまの状態</legend><div className={s.statusOptions}>{(Object.keys(labels) as ReadingStatus[]).map(value => <label className={`${s.statusOption} ${draft.status === value ? s.statusSelected : ""}`} key={value}><input type="radio" name="reading-status" value={value} checked={draft.status === value} onChange={() => setDraft(previous => ({ ...previous, status: value }))} />{labels[value]}</label>)}</div></fieldset>
        <label className={s.field}>ひとこと <small>任意</small><textarea rows={4} value={draft.comment} disabled={locked} onChange={event => setDraft(previous => ({ ...previous, comment: event.target.value }))} placeholder="あと一章だけ、のつもりだった。" aria-describedby="comment-count" /><span id="comment-count" className={s.characterCount}>{length(draft.comment)} / 200文字</span></label>
        <label className={s.checkbox}><input type="checkbox" checked={draft.spoiler} disabled={locked} onChange={event => setDraft(previous => ({ ...previous, spoiler: event.target.checked }))} /><span>ネタバレを含む<small>ひとことは、開くまで表示しません。</small></span></label>
        {attempt && !posting && <p className={s.hint}>保存結果が未確認です。同じ内容で再送して確認します。二重の記録にはしません。</p>}
        {conflict ? <><p className={s.hint}>別の画面で記録が更新された可能性があります。入力は保持しています。</p><button className={s.secondary} type="button" disabled={posting} onClick={() => void confirmLatest()}>最新の状態を確認する</button></> : <button className={s.primary} type="submit" disabled={posting || !selected}>{posting ? "記録しています…" : attempt ? "同じ内容で保存結果を確認" : preview ? "見本に記録する ↗" : "この瞬間を記録する ↗"}</button>}
        <p className={s.hint}>{preview ? "見本だけの記録です。再読み込みするとリセットされます。" : "投稿時刻は自動で記録されます。"}</p>
      </form>}
    </section>}
    {!unavailable && tab === "books" && <section>
      {adding ? <form className={s.form} onSubmit={addBook} noValidate>
        <label className={s.field}>タイトル
          <input ref={titleInput} value={bookTitle} disabled={bookBusy || bookUncertain} onChange={event => { setBookTitle(event.target.value); setTitleError(""); }} placeholder="本のタイトル" required aria-invalid={!!titleError} aria-describedby={titleError ? "book-title-error" : undefined} />
          {titleError && <span id="book-title-error" className={s.error} role="alert">{titleError}</span>}
        </label>
        <label className={s.field}>著者 <small>任意</small><textarea rows={2} value={authors} disabled={bookBusy || bookUncertain} onChange={event => setAuthors(event.target.value)} placeholder="著者名" /><span className={s.hint}>複数いる場合は、1行に1人ずつ。</span></label>
        {bookUncertain ? <div className={s.panel}><p>保存されている可能性があります。一覧を更新して確認してから、追加し直してください。</p><button className={s.secondary} type="button" disabled={loading} onClick={() => { closeBookForm(); void load(); }}>本の一覧を更新する</button><button className={s.textButton} type="button" onClick={() => { setBookUncertain(false); setError(""); }}>一覧を確認しました。入力に戻る</button></div> : <button type="submit" className={s.primary} disabled={bookBusy}>{bookBusy ? "追加しています…" : "本棚に追加する"}</button>}
      </form> : <>
        {books.length > 0 && <label className={s.search}>
          <span className={s.visuallyHidden}>この本棚のタイトル・著者で検索</span>
          <input type="search" className={s.searchInput} placeholder="この本棚の本を検索" value={query} onChange={event => setQuery(event.target.value)} />
        </label>}
        <div className={s.listStatus}>
          <p className={s.hint}>{query.trim() ? `${filtered.length}冊の検索結果` : `${books.length}冊`}</p>
          <button className={s.textButton} type="button" aria-label="本の一覧を更新" disabled={loading || posting || bookBusy} onClick={() => void load()}>一覧を更新</button>
        </div>
        {filtered.length > 0 && <ul className={s.library}>{filtered.map(book => {
          const record = records.find(item => item.bookId === book.bookId);
          const member = shelf.members.find(item => item.userId === book.addedBy);
          const content = <>
            <Cover book={book} small />
            <span className={s.bookInfo}>
              <strong className={s.bookTitle}>{book.title}</strong>
              <span className={s.bookMeta}>{book.authors.join("・") || "著者未設定"}</span>
              <span className={s.bookMeta}>{book.addedBy === profile.user_id ? "あなたが追加" : member ? `${member.displayName}が追加` : "追加者不明"}{record ? ` · ${labels[record.status]}` : ""}</span>
              {record?.finishedAt && <span className={s.bookStatus}>✓ あなたは読了済み</span>}
            </span>
          </>;
          return <li className={s.bookEntry} key={book.bookId}>
            {recordEnabled
              ? <button className={s.bookRow} onClick={() => writeBook(book.bookId)}>{content}<Icon name="arrow" /></button>
              : <div className={s.bookRow}>{content}</div>}
            {canDeleteBook(book) && <button
              className={s.deleteButton}
              type="button"
              aria-label={`「${book.title}」を削除`}
              disabled={loading || bookBusy || locked || unverifiedDeletion}
              onClick={() => setDeleteTarget(book)}
            >削除</button>}
          </li>;
        })}</ul>}
        {!filtered.length && <div className={s.empty}>
          <Icon name="books" />
          <h3>{books.length ? "本が見つかりませんでした" : "この本棚は空です"}</h3>
          {books.length > 0 && <button className={s.secondary} type="button" onClick={() => setQuery("")}>検索をクリア</button>}
        </div>}
      </>}
    </section>}
    {deleteTarget && <DeleteConfirmation
      title="本を削除しますか？"
      name={deleteTarget.title}
      detail="本棚から削除されます。"
      pending={bookBusy}
      onCancel={() => setDeleteTarget(null)}
      onConfirm={() => void deleteBook()}
    />}
    {shareTarget && <ShareDialog post={shareTarget} preview={preview} onClose={() => setShareTarget(null)} />}
  </main>
    {showTabs && <nav ref={menu} className={s.tabs} aria-label="本棚のメニュー">
      {([{ id: "feed", label: "ログ" }, { id: "write", label: "記録" }, { id: "books", label: "本棚" }] as const).map(item =>
        <button key={item.id} className={`${s.navButton} ${tab === item.id ? s.navActive : ""}`} aria-current={tab === item.id ? "page" : undefined} onClick={() => navigate(item.id)}>
          <span className={s.navIcon}><Icon name={item.id} /></span>
          <span>{item.label}</span>
        </button>
      )}
    </nav>}
  </>;
}
