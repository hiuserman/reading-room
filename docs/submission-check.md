# 提出項目チェック（現行main・公開環境）

判定は「確認済み」「一部確認」「未確認」。コード上に存在することと本番で全操作を実演できたことを区別する。今回の基準は[要件定義](requirements.md)と現行main。以前の目標資料は対象外。

| 項目 | 判定 | 場所・確認根拠 |
| --- | --- | --- |
| 要件定義と機能設計の対応 | 確認済み | [要件定義](requirements.md) F-01〜F-11 → [機能設計](functional-design.md)の対応表。未提供機能は別記 |
| 非機能要求 | 一部確認 | [要件定義](requirements.md)「非機能要件」。構成値は[Terraform](../infra/api/main.tf)、[CI](../.github/workflows/ci.yml)。性能・可用性の実測値は未確認 |
| 画面遷移図 | 確認済み | [画面遷移図](diagrams/screen-transition.svg)／[ソース](diagrams/screen-transition.mmd)。実装は[reading-app.tsx](../frontend/app/reading/reading-app.tsx)と[library.tsx](../frontend/app/reading/library.tsx) |
| ER図 | 確認済み | [ER図](diagrams/submission-er.svg)／[テーブル表](data-model.md)。物理キーは[Terraform](../infra/api/) |
| フローチャート | 確認済み | [全体フロー](diagrams/app-flow.svg)と[投稿処理](diagrams/reading-post-flow.svg) |
| コーディング：要件対応 | 一部確認 | [main.go](../App/main.go)の登録ルート、[record](../App/record/)・[shelf](../App/shelf/)・[book](../App/book/)と[フロント](../frontend/app/reading/)。機能単位の受入テストは一部のみ |
| 命名規則 | 一部確認 | Goはhandler/service/store/modelに分割。例：[record](../App/record/)。全識別子のレビューは未実施 |
| インデント | 一部確認 | Goの`gofmt -l`は差分なし。TSの型検査・ビルドは成功したが、専用の整形検査は未設定 |
| 一貫性 | 一部確認 | Goパッケージ分割とHTTPハンドラーの構造は概ね統一。ローカル学習用の本APIと本番の本APIには差がある |
| 可読性 | 一部確認 | Go各パッケージに処理コメント、[機能設計](functional-design.md)と[API契約](api.yaml)。全コードの第三者レビューは未実施 |
| ユニットテスト | 一部確認 | [auth](../App/auth/)、[user](../App/user/)、[record](../App/record/)にテスト。mainとshelfにはテストファイルなし |
| 結合テスト | 一部確認 | [本削除のDynamoDB結合テスト](../App/book/delete_integration_test.go)は接続先環境変数が必要。今回の通常の`go test ./...`ではスキップされる。公開環境の一連操作の自動テストはない |
| 不要なデバッグコード | 一部確認 | 明らかなconsole出力は主要画面に見当たらないが、`/mock`と`/dev`は公開ビルドに含む。ローカル学習用[store.go](../App/book/store.go)にpanicが残る |
| 本番公開 | 確認済み | [公開画面](https://dwryuh9by77z3.cloudfront.net/)と[API health](https://6n9n6qs6dg.execute-api.ap-northeast-1.amazonaws.com/api/health)をブラウザーで確認。[mainのCI #47](https://github.com/hiuserman/reading-room/actions/runs/47535485136)でGo・フロントの検査、Lambda・S3配信、API health、CloudFront無効化が成功 |
| 各ブラウザーの動作 | 未確認 | スマートフォン向けCSSとフォーカス表示は[reading.module.css](../frontend/app/reading/reading.module.css)。Chrome、Safari、Firefox等の実機横断確認は未実施 |
| 画面遷移図どおりの遷移 | 一部確認 | 画面状態とボタン遷移は[reading-app.tsx](../frontend/app/reading/reading-app.tsx)、[library.tsx](../frontend/app/reading/library.tsx)。全遷移の実機テストは未実施 |
| フローチャートどおりの処理 | 一部確認 | [record/service.go](../App/record/service.go)と[store.go](../App/record/store.go)で投稿の検証・同時保存を確認。公開環境で全分岐は未検証 |
| DBとER図の整合 | 一部確認 | 7テーブルのキーは[Terraform](../infra/api/)と[データモデル](data-model.md)を照合。既存データの属性分布・削除後の論理参照は未検証。DynamoDBには外部キーなし |
| リンク・ボタンの挙動 | 一部確認 | 実装済み操作は[フロント](../frontend/app/reading/)に接続。招待コードは提供予定表示。全ボタンの手動確認は未実施 |
| ユーザビリティ | 一部確認 | 430px中央/スマホ幅、タップ領域とフォーカスを[CSS](../frontend/app/reading/reading.module.css)で考慮。初見ユーザーのタスクテストは未実施 |
| エラーハンドリング | 一部確認 | Go各handlerで400/401/403/404/409/503等を返し、[library.tsx](../frontend/app/reading/library.tsx)でエラーと再試行導線を表示。全ケースの本番検証は未実施 |

## 機能上の残る差

- 招待コード参加と投稿一覧GETは未実装。ログは同じタブの直近6件のみ。
- 共有URLはURL内スナップショットで、リンクを知る人が閲覧できる。更新同期・取り消し・サーバーによる真正性の証明はない。
- 本を削除しても過去の投稿・読書状態は自動削除されず、論理参照が残りうる。

## 今回の検証

- `docker compose run --rm --no-deps backend go test ./...`：成功。auth、book、record、userはテストを実行。main、shelfはテストファイルなし。本削除のDB結合テストは環境変数未設定のためスキップ。
- `docker compose run --rm --no-deps backend go vet ./...`：成功。
- `docker compose exec -T frontend npm run build`、ビルド後の`npm run typecheck`：成功。静的ルート`/`、`/dev`、`/mock`、`/share`を出力。
- Mermaid図をSVGとPNGへレンダリングし、構成・ER・画面遷移・フローの出力を確認。
- [mainのCI #47](https://github.com/hiuserman/reading-room/actions/runs/47535485136)の全4ジョブ成功をGitHub Actionsで確認。
- 公開画面でトップ、本棚へのログイン導線、Cognitoのサインイン画面、API health、未認証の`/api/me`拒否を確認。公開`/mock`でログ・記録・本への遷移、検索、ネタバレ開閉、共有ダイアログを確認。`/mock`の結果は実データの受入テストには含めない。
- 利用者のログイン後、本番画面でプロフィール表示、本棚2件の一覧、本棚ごとの本1冊、参加者1人、読書状態と検索結果を確認。既存の本に「提出前の動作確認」を1件投稿し、ログ・共有ダイアログ・リンクコピー、同じタブでの再読み込み後の再表示を確認した。これは本番データへの追加操作であり、投稿の削除APIはない。
- 共有リンクを別の画面で開く操作はブラウザーのURL安全制限で拒否されたため、共有先の表示は未確認。アカウント新規登録、別アカウントの参加権限、削除、複数ブラウザー実機、実DB属性の照合も未実施。ローカルAWS CLIはDynamoDBのエンドポイントへ接続できず、Terraformの`validate`はプロバイダーが応答せず完了しなかった。
