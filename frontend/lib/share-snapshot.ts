import type { Post, ReadingStatus } from "./reading-api";

export type ShareSnapshot = {
  version: 2 | 3;
  title: string;
  status: ReadingStatus;
  preview: boolean;
  comment?: string;
  containsSpoiler?: boolean;
  createdAt?: string;
};

const MAX_FRAGMENT_LENGTH = 4096;

export function createShareUrl(post: Post, preview: boolean, origin: string): string {
  const snapshot: ShareSnapshot = {
    version: 3,
    title: post.book.title,
    status: post.status,
    preview,
    comment: post.comment,
    containsSpoiler: post.containsSpoiler,
    createdAt: post.createdAt,
  };
  const bytes = new TextEncoder().encode(JSON.stringify(snapshot));
  const encoded = btoa(Array.from(bytes, byte => String.fromCharCode(byte)).join(""))
    .replace(/\+/g, "-")
    .replace(/\//g, "_")
    .replace(/=+$/, "");
  const path = process.env.NODE_ENV === "development" ? "/share" : "/share.html";
  const url = new URL(path, origin);
  url.hash = `r=${encoded}`;
  return url.toString();
}

export function readShareSnapshot(hash: string): ShareSnapshot | null {
  if (!hash.startsWith("#r=")) return null;
  const encoded = hash.slice(3);
  if (!encoded || encoded.length > MAX_FRAGMENT_LENGTH || !/^[A-Za-z0-9_-]+$/.test(encoded)) return null;

  try {
    const base64 = encoded.replace(/-/g, "+").replace(/_/g, "/").padEnd(Math.ceil(encoded.length / 4) * 4, "=");
    const bytes = Uint8Array.from(atob(base64), character => character.charCodeAt(0));
    const value: unknown = JSON.parse(new TextDecoder("utf-8", { fatal: true }).decode(bytes));
    if (!value || typeof value !== "object" || Array.isArray(value)) return null;
    const snapshot = value as Record<string, unknown>;
    if ((snapshot.version !== 2 && snapshot.version !== 3) || typeof snapshot.title !== "string" ||
      snapshot.title.trim() !== snapshot.title || !snapshot.title || Array.from(snapshot.title).length > 200 ||
      (snapshot.status !== "reading" && snapshot.status !== "paused" && snapshot.status !== "finished") ||
      typeof snapshot.preview !== "boolean") return null;
    if (snapshot.version === 3 && (typeof snapshot.comment !== "string" || Array.from(snapshot.comment).length > 200 ||
      typeof snapshot.containsSpoiler !== "boolean" || typeof snapshot.createdAt !== "string" ||
      !Number.isFinite(Date.parse(snapshot.createdAt)))) return null;
    return snapshot as ShareSnapshot;
  } catch {
    return null;
  }
}
