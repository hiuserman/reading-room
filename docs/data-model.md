# 現行DynamoDBデータモデル

[ER図](diagrams/submission-er.svg) · [Mermaidソース](diagrams/submission-er.mmd) · [要件定義](requirements.md)

ER図は論理的な関連を示す。DynamoDBには外部キー制約がない。キーの正式な定義は`infra/api/*.tf`、属性はGoの各modelとstoreを参照する。複合キーの2番目がSK。

| テーブル | PK | SK | 主な属性と用途 |
| --- | --- | --- | --- |
| Users | user_id | なし | display_name、created_at。Cognitoの主体に対応 |
| Shelves | shelfId | なし | name、createdBy、createdAt、booksRevision、deletedAt。削除は時刻で管理 |
| ShelfMembers | shelfId | userId | role、status、joinedAt。userId-shelfId-indexで参加棚を検索 |
| ShelfBooks | shelfId | bookId | title、authors（文字列配列）、createdAt、addedBy、coverUrl（任意）。登録本 |
| ReadingRecords | shelfId | userBookId | userId、bookId、status、updatedAt、finishedAt、version。本人と本ごとの最新値 |
| ReadingPosts | shelfId | postKey | postId、bookId、userId、status、comment、containsSpoiler、createdAt。投稿時点の履歴 |
| RequestDedup | scopeKey | requestId | payloadHash、response、createdAt。投稿の再送判定 |

`userBookId = userId#bookId`。`postKey`は固定桁のUTC日時とUUIDをつないで、棚内の投稿順に使う。`scopeKey`は棚・ユーザー・操作の組合せ、`requestId`は`Idempotency-Key`。読書状態は`reading`、`paused`、`finished`。未記録はレコードなし。ページ数や読書時間は保持しない。

本の削除はShelfBooksからの削除で、過去のReadingPostsとReadingRecordsを連動削除しない。削除後に論理参照が残る可能性がある。本棚は本が残る場合に削除を拒否する。これは提出チェックの整合性確認で残る制約として扱う。

古い`data-model-ja*`図は旧案。現行の照合対象は本書、`submission-er`、Terraform。
