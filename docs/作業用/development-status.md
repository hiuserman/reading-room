# 実装状況

## 現行main・公開環境の要約

提出時点の正本は[要件定義](../requirements.md)、[機能設計](../functional-design.md)、[構成図](../architecture.md)、[データモデル](../data-model.md)、[API仕様](../api.yaml)、[提出チェック](../submission-check.md)。下記は作業当時の時系列メモであり、「未実装」「ローカルブランチ」等は現在の判定ではない。

現在、Cognito認証、プロフィール、本棚・本の登録/一覧/削除、読書投稿、本人の読書状態GET、投稿直後の共有URL、GitHub ActionsからのAWS配信がmainにある。投稿一覧GETと招待コード参加はない。公開ログは同一タブの直近6件を保持する。

## ログ画面の再表示（2026-12-05）

- 投稿一覧APIの公開まで、投稿成功時の直近6件を利用中のブラウザータブに保持する。本棚一覧から戻った場合や同じタブの再読み込み後もログ画面に表示する。ログアウト時にはこの表示用データを消す。
- DBに保存された読書状態はGET `/api/shelves/{shelfId}/reading` で取得する。過去のひとことを別タブ・別端末で再取得するには、未実装のGET `/api/shelves/{shelfId}/posts` が必要。

## 投稿直後の共有（2026-12-05、公開済み）

- 公開ビルドで `NEXT_PUBLIC_RECORD_API_ENABLED=true` にすると、認証済みの本人が本棚の本を選び、POST `/api/shelves/{shelfId}/posts` で読書状態・ひとこと・ネタバレ指定を保存できる。GET `/api/shelves/{shelfId}/reading` で本人の最新状態とバージョンを取得する。
- 保存直後の投稿から、ログインなしで開ける共有URLを作る。URLには本のタイトル・読書状態・投稿時刻・ひとこと・ネタバレ指定を含む。アカウント情報は含めない。ネタバレ指定のひとことは受け取り側で開くまで隠す。
- 共有ページはURL内のスナップショットを表示する。DBの最新状態とは連動せず、サーバーによる投稿内容の証明やリンクの取り消しはできない。
- GET `/api/shelves/{shelfId}/posts` と招待参加は未実装。したがって他の参加者の投稿一覧はまだ表示しない。`/mock` は架空データの見本。
- mainへの取り込み後、CIからCloudFrontへ反映済み。

## 読書テーブルのTerraform定義（2026-12-05、ローカルブランチ）

- ReadingRecords（shelfId＋userBookId）とReadingPosts（shelfId＋postKey）の定義、Lambdaのテーブル名環境変数、読み書き用IAM権限をAWSへ適用した。適用後のTerraform planは差分なし。公開health APIも200で応答した。Goのルート登録はまだ行っていない。
- Goの`App/record`は投稿と最新状態の保存処理を実装中。RequestDedupによる再送防止と読書APIの公開は未実装。
- RequestDedup（scopeKey＋requestId）をAWSへ作成し、Lambdaのテーブル名と読み書き権限を追加した。API GatewayのCORSにIdempotency-Keyを追加し、公開元からのプリフライト204、health 200、Terraform差分なしを確認した。
- GitHub Actions用ロールのTerraform信頼条件を、AWS上の既存設定と同じ数値ID付きOIDC `sub` に合わせた。ロール本体のAWS側変更は発生していない。

## 読書記録の設計変更（2026-12-05、ローカルブランチ）

- 提出版の読書記録から現在ページを除外。記録する内容は本・読書状態・ひとこと・ネタバレ指定とする。フロントの入力、モック、共有カード、提出用ER図とAPI目標契約を更新した。
- Goの`App/record/model.go`からも`CurrentPage`を除外済み。読書APIはまだ公開していない。

## 共有スナップショットの暫定版（2026-12-02、ローカルブランチ）

- `codex/reading-share-preview` で本人の読書ログに共有操作を追加。タイトル・状態だけをURLに含め、ログインなしの静的ページで表示する。ひとこと・本人IDは含めない。
- `/mock` では共有導線を見本データで試せる。公開版の読書APIは引き続き無効で、記録API・記録用テーブル・AWSへの配信は未実施。
- 共有リンクは作成時点のスナップショットで、DB上の最新状態との同期やサーバーによる内容の証明は行わない。

## 本棚の画面導線（2026-11-29）

- 本棚一覧の上部から作成でき、作成後はその棚の本の一覧を開く。本棚の上部に「本棚一覧」と「本棚の設定」を表示する。
- メンバー・招待・本棚削除は本棚の設定から操作する。プロフィールは本棚一覧から開く。設定から本棚に戻ると検索条件を保持する。
- 公開版の未実装機能は各画面に注記する。読書ログ・記録のタブは見本から試せる。
- スマホ幅の見本で本棚作成、本の追加と削除、空の本棚の削除を確認。型チェックと静的ビルドが通り、CloudFrontへ配信済み。

## Tsuzuriの公開版（2026-11-28）

- CloudFrontの公開版は「Tsuzuri」の表記を使用。本棚を開くと「ログ・記録・本」が並び、最初は「本」を表示する。[/](https://dwryuh9by77z3.cloudfront.net/)
- Cognitoの登録・ログイン、プロフィール、本棚の作成・一覧・詳細、本の手入力・一覧・削除、空の本棚の削除が公開対象。本はオーナーか登録者、空の本棚はオーナーが削除できる。
- 読書ログ・進捗記録・招待・外部書誌検索・ISBNからの自動入力は未実装と表示する。公開の見本画面ではサンプルデータで操作できる。[/mock](https://dwryuh9by77z3.cloudfront.net/mock)
- CloudFrontの配信、Cognitoのログイン画面、削除APIのCORSと未ログイン時の401を確認。削除と権限の検証はDynamoDB Localで実施。本番でログインした状態の削除は未検証。

## フロント完成形への更新（2026-11-24）
- `/` はログイン・プロフィール・本棚・読書3タブのアプリ画面、以前の接続確認は `/dev` へ移動。
- `/mock` は同じUIを架空データで操作する明示的プレビュー。本棚作成・参加・本追加・投稿・ネタバレ開閉。保存はメモリー内のみ。
- 実APIはGET/POST `/api/me` のみ。本棚・本・投稿は `NEXT_PUBLIC_READING_API_ENABLED` が既定無効で、公開機能として成功扱いしない。
- Go実装用の契約は `frontend-api-handoff.md`。Go・DB・AWSの変更はなし。
- 型チェック・静的ビルド成功。ブラウザー接続が利用できず、操作・見た目の実ブラウザー検証は未完了。
- 2026-11-24再配信完了。公開API設定・読書API無効でビルド、S3反映・CloudFrontキャッシュ更新完了。`/`・`/mock`・`/dev`はHTTP 200を確認。静的ページの直接アクセス用にmock.html/dev.htmlを拡張子なしのS3キーにも配置（今後の配信でも同期が必要）。

## プロフィールAPI接続の追記（以下の記録より優先）
- GoのGET/POST /api/me、JWT検証、Usersテーブル・IAM・認証付きAPI Gatewayルートが実装された。未認証の401は利用者が確認済み。
- フロントはアクセストークンで/api/meを取得し、未登録なら表示名フォーム、登録成功なら返却されたプロフィールを表示する。再取得・401・403・409・通信エラーに対応。表示名の編集APIはない。
- フロントのJSONはGoに合わせてuser_id/display_name/created_at。認証済みの実アカウントによる404→201→200の通し確認は未確認。モックとは独立。

## 最新追記 2026-11-23（以下の過去記録より優先）
- S3＋CloudFrontのフロント公開、API Gateway＋Lambda＋GinのGET /api/healthは利用者が疎通確認済み。DB疎通は行わない。
- Cognito User Pool・メール自己登録・Hosted UI・公開クライアント・独自scope・API Gateway JWT authorizerをTerraformで作成済み。
- フロントにPKCEログイン、トップでのcallback処理、ログアウト、期限切れ案内を追加。実アカウントのメール確認を含む通し確認は利用者が実施する。
- JWT authorizerを適用した業務APIルートはまだない。healthのみ公開。本棚参加権限・GET /api/me・Usersの永続化は未実装。
- ローカルGoの本登録処理は維持。Lambdaでは本登録ルートを登録しない。今回Goコードは変更していない。
- API GatewayのCORSはCloudFront・localhost:3000からGETとAuthorization/Content-Typeを許可。ローカルGoのCORSとは別設定。
- 詳細と次のGo課題は[認証引き継ぎ](auth-handoff.md)。モックは引き続きサンプルデータ。

## 過去の確認記録
2026-11-16 ／ 手元のコードを確認。GitHub側のマージ状態とは別。

## 実コード
- GinのGET /api/healthは固定200とHello, World!を返す。DB疎通チェックは現在行わない。
- POST /api/shelves/{shelfID}/books: title/authorsをJSONで受信、UUIDを生成しShelfBooksへ保存。成功200。書名必須の検証なし、createdAtは固定。
- book.GetBooksByShelfIDはScanとフィルターによる取得関数。main.goにGETルートの登録はまだない。ページ取得・空配列対応は未実装。
- CORS未設定。ブラウザーのlocalhost:3000から直接APIを呼ぶにはGo側の許可設定が必要。
- / はAPI接続確認。/mockは投稿・進捗・ネタバレ開閉と本棚を試せる見本。サンプルデータで、再読込でリセット。
- 投稿・最新状態・メンバー権限・認証・ISBN・AWS配備は未実装。

## 次のバックエンド課題
1. 一覧GETルート、Query＋ページ取得、空配列、context伝播。
2. 登録の入力検証、現在日時、201と登録本レスポンス。
3. localhost:3000のCORS（GET/POST/OPTIONS、Content-Type）。
4. ReadingPostsとReadingRecordsの保存・取得・入力検証。
5. 認証と本棚参加権限。公開前に必須。

GoコードとDBは今回変更していない。現行APIはapi.yaml、提出用の目標APIはrequirements.mdを参照。

## UI改訂 2026-11-17
/mockを幅430pxの中央配置へ刷新。みんな／記録する／本の3画面。タブ間でサンプル投稿を保持し、再読込でリセット。Go・DB・認証は変更なし。

## バックエンド設計更新 2026-11-17
[実装計画](backend-plan.md)に画面別API、JSON、配置案、期限までの作業順を追加。ReadingRecordsの目標キーを棚＋本人/本へ変更し、RequestDedupの目標テーブルを追加。実装済みAPI・Go・実DBは今回変更していない。最初の作業は本GETルートとQueryによる一覧取得。
