# 現行のシステム構成

[構成図](diagrams/current-architecture.svg) · [Mermaidソース](diagrams/current-architecture.mmd)

本書は現在の本番環境とGitHub mainの実装を記録する。以前の`01-...`〜`04-...`図は当時の案であり、現行構成の確認には使わない。

## 公開環境

ブラウザーはCloudFrontからS3のNext.js静的出力を取得し、別経路でAPI GatewayへHTTPSリクエストする。認証はCognito User PoolのOAuthで、API GatewayのJWT authorizerとGoのmiddlewareでアクセストークンを検証する。API GatewayはGo/Ginを実行するLambdaに渡す。Goは参加権限を確認してDynamoDBのUsers、Shelves、ShelfMembers、ShelfBooks、ReadingPosts、ReadingRecords、RequestDedupへアクセスする。CloudWatch LogsにLambdaログを記録する。

公開画面: [CloudFront](https://dwryuh9by77z3.cloudfront.net/) · API: [health](https://6n9n6qs6dg.execute-api.ap-northeast-1.amazonaws.com/api/health)

`frontend/next.config.ts`で静的出力を設定する。API GatewayのCORSはCloudFrontのオリジンを許可する。Terraformは`infra/api/`、GitHub Actionsは`.github/workflows/ci.yml`。mainへのpush時にGo APIと静的画面の検査・ビルド・自動配信を行う。AWS認証はGitHub OIDCを使用する。Lambdaは10秒/256MB、Gateway既定の制限は毎秒5件・バースト10件、ログ保持は7日。

## ローカル環境

`docker compose up -d --build`でfrontend (3000)、backend (8080)、dynamodb-local (8000)、dynamodb-admin (8001)を起動する。ローカルのbackendは学習用のhealthと本のPOSTだけを登録し、Lambdaの認証付きルートと同一ではない。Go変更後はbackendを再起動する。

## 現時点の境界

`POST /posts`と`GET /reading`は登録済み。一方`GET /posts`、招待コードによる参加API、ISBN検索はない。共有URLはフロントが生成するスナップショットで、DBへの公開読取APIではない。APIの詳細は[api.yaml](api.yaml)。
