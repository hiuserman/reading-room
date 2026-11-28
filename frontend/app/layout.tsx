import type { Metadata, Viewport } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "Tsuzuri — 共同本棚と読書ログ",
  description: "自分の本棚を作り、読みたい本や読んだ本を一冊ずつ登録できます。",
};

export const viewport: Viewport = { viewportFit: "cover" };

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return <html lang="ja"><body>{children}</body></html>;
}
