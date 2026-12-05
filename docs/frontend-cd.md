# フロントの自動配信

`.github/workflows/ci.yml` は push とPRでGoとNext.jsを検査する。`main` へのpushで両方の検査が成功した場合だけ、同じワークフローが生成済みの静的サイトをS3へ配置し、CloudFrontのキャッシュを更新する。PRや作業ブランチからは配信しない。

## AWSへの接続

`infra/api/github_actions.tf` がGitHub Actions用OIDCプロバイダーと配信ロールを定義する。ロールを引き受けられるのは `hiuserman/reading-room` の `main` から実行したジョブだけ。信頼条件の`sub`にはGitHubが発行する所有者IDとリポジトリIDを含む形式を使う。権限は既存のフロント配信用S3バケットの一覧取得・配置・削除と、既存CloudFrontディストリビューションのキャッシュ更新に限定する。長期アクセスキーをGitHubへ保存しない。

Terraformのstateは現在ローカルの `infra/api/terraform.tfstate` にある。今回の3リソースは2026-12-03に適用済み。CIはTerraformを実行しない。AWS設定の変更は手元で `terraform plan` を確認して適用する。

## 配信内容

- Next.jsの `output: "export"` により `frontend/out` を生成する。
- 公開APIとCognitoの設定はビルド時にワークフローの `NEXT_PUBLIC_*` 環境変数から渡す。これらは公開される設定値であり、秘密情報ではない。APIやCognitoの接続先を変更したときはワークフローも更新する。
- `NEXT_PUBLIC_RECORD_API_ENABLED=true` で投稿保存と本人の読書状態取得を有効にする。投稿直後の記録は共有URLにできる。
- `NEXT_PUBLIC_READING_API_ENABLED=false` は投稿一覧APIの公開後に切り替える。招待機能は別途実装する。
- S3には静的出力を同期し、古いファイルを削除する。`/mock` と `/dev` の直接アクセス用キーもHTMLとして配置する。
- CloudFrontの `/*` を無効化する。公開URLは `https://dwryuh9by77z3.cloudfront.net/`。

## 確認方法

1. この変更を含むブランチをpushし、GitHubのActionsタブで `backend` と `frontend` が成功することを確認する。この段階では配信ジョブはスキップされる。
2. `main` に取り込んだ後のCIで `deploy-frontend` が成功することを確認する。
3. 公開URLの `/`、`/mock`、`/dev` を開き、更新後の画面を確認する。

Go/Lambdaの自動配備はこのラインに含めない。既存のローカルTerraform stateとGoの実装確認手順を維持する。
