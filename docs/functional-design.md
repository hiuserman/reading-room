# 機能設計（現行main）

[要件定義](requirements.md)のF番号を、実装箇所と画面に対応させる。画面遷移は[図](diagrams/screen-transition.svg)、全体処理は[図](diagrams/app-flow.svg)。

| 要件 | 画面・操作 | API / Go | 保存先 |
| --- | --- | --- | --- |
| F-01 | ログイン・ログアウト | Cognito OAuth、`auth/middleware.go`、`auth/verifier.go` | Cognito |
| F-02 | プロフィール | `GET/POST /api/me`、`user/handler.go` | Users |
| F-03 | 本棚一覧・作成・詳細 | `GET/POST /api/shelves`、`GET /api/shelves/{shelfId}`、`shelf/handler.go`・`service.go` | Shelves / ShelfMembers |
| F-04 | 本棚の設定→削除 | `DELETE /api/shelves/{shelfId}` | Shelves / ShelfMembers |
| F-05 | 本の一覧・追加・検索 | `GET/POST /api/shelves/{shelfId}/books`、`book/handler.go`。検索は`frontend/app/reading/library.tsx`内 | ShelfBooks |
| F-06 | 本を選んで削除 | `DELETE /api/shelves/{shelfId}/books/{bookId}` | ShelfBooks |
| F-07 | 記録フォーム→投稿 | `POST /api/shelves/{shelfId}/posts`、`record/handler.go`・`service.go`・`store.go` | ReadingPosts / ReadingRecords / RequestDedup |
| F-08 | 本人の読書状態 | `GET /api/shelves/{shelfId}/reading` | ReadingRecords |
| F-09 | ログ画面 | `frontend/app/reading/library.tsx`のsessionStorage | このタブのみ |
| F-10 | ログ・共有画面の開閉 | `frontend/app/reading/library.tsx`、`frontend/app/share` | 画面状態 |
| F-11 | 共有ダイアログ→共有画面 | `frontend/app/reading/share-dialog.tsx`、`frontend/lib/share-snapshot.ts`、`frontend/app/share` | URLフラグメント |
| F-12 | ログ・記録・本の画面遷移 | `frontend/app/reading/reading-app.tsx`、`library.tsx` | 画面状態 |

## 主な処理

1. 静的画面をCloudFront経由で開き、Cognitoでログインする。
2. アクセストークンを付けてAPI Gatewayへリクエストする。Gatewayの認可とGoのmiddlewareを通過する。
3. HandlerがHTTP入力と応答を扱い、Serviceが参加権限と業務条件を確認する。StoreがDynamoDBを操作する。
4. 投稿時は本の存在・現在のversion・再送キーを確認し、3テーブルをTransactWriteItemsで保存する。
5. 投稿の応答をログに最大6件保持する。画面を開き直した際は同一タブのsessionStorageから復元する。全員の投稿一覧GETはない。

## 画面とエラー

画面はログイン→プロフィール→本棚一覧→本棚（ログ・記録・本）を中心に遷移する。設定から空の本棚削除、本の一覧から登録・削除、投稿後に共有ダイアログを開ける。招待コード画面は提供予定表示。

HTTP 400は入力修正、401は再ログイン、403は本棚の選択し直し、409は最新状態を再取得、503は再試行の案内に使う。画面の表示は`frontend/app/reading/library.tsx`などを参照。個々のエラー表示の実機網羅確認は[提出チェック](submission-check.md)に記載。
