# Tsuzuri 共同本棚・読書記録アプリ

## 資料
- [現在のAPI仕様](docs/api.yaml)
- [要件](docs/requirements.md) / [構成図](docs/architecture.md) / [DB設計案](docs/data-model.md)
トップの `/` が公開画面、`/mock` は架空データで操作を試す見本画面です。現行の実装範囲は[要件定義](docs/requirements.md)と[提出チェック](docs/submission-check.md)を参照してください。

## 起動
GitとDocker Desktop（Linuxコンテナ）が必要です。ホストへのGo/Nodeインストールは不要。
cloneしたフォルダーで実行します。

```powershell
docker compose up -d --build
docker compose ps
Invoke-RestMethod http://localhost:8080/api/health
```

| URL | 用途 |
| --- | --- |
| http://localhost:3000/ | 現行の画面 |
| http://localhost:3000/mock | 未接続のUIモック |
| http://localhost:8001/ | DB管理画面 |
| http://localhost:8080/api/health | Goの疎通確認 |

8000はDB本体でWeb画面はありません。healthはGoの応答確認のみでDB疎通を保証しません。
停止は docker compose stop。Go編集後は docker compose restart backend。
bind mountは自動再起動ではありません。

## 登録の試作を確認する場合
既存のShelfBooksを使います。キーはshelfId（String）とbookId（String）。既存テーブルを削除しないでください。
POST /api/shelves/1/books にtitle（文字列）とauthors（文字列配列）のJSONを送るとUUID付きで登録します。
ローカルの試作ルートは、本番Lambdaの認証付きAPIと別の実装です。試作ルートでは日時が固定で、書名の必須チェックはありません。GETルートも登録していません。

`/mock` は架空の本棚・投稿・読書状態・ネタバレ表示を操作できる見本です。再読込でリセットされます。
[提出用要件](docs/requirements.md)と[過去の作業記録](docs/作業用/development-status.md)を参照してください。
DB実データはGitに含みません。

## 検証
```powershell
docker compose run --rm --no-deps backend go vet ./...
docker compose run --rm --no-deps backend go test ./...
docker compose run --rm --no-deps backend go build ./...
docker compose run --rm --no-deps frontend npm run typecheck
docker compose run --rm --no-deps frontend npm run build
```
GitHub Actionsでも同種の検証を実行します。Goにはauth、book、record、userのテストがあります。本削除のDB結合テストは接続先環境変数を設定したときだけ実行されます。

## 開発の進め方
AGENTS.mdに担当範囲、.agents/skillsにfrontend-feature・api-contract-review・go-reviewを用意しています。
mainを共有基準にし、以後はfeature/機能名で小さく変更しPRで確認します。
個人用設定・DB実データ・秘密情報は共有しません。先生はclone後に上記手順で起動できます。

将来案は[作業用の実装計画](docs/作業用/backend-plan.md)に残しています。実装済みのAPI仕様は[API契約](docs/api.yaml)を参照してください。
