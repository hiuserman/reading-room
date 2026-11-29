package book

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// ローカル学習用テーブルに本を保存する
func CreateBook(book Book, db *dynamodb.Client) error {
	item, err := attributevalue.MarshalMap(book)
	if err != nil {
		panic(err)
	}
	_, err = db.PutItem(context.TODO(), &dynamodb.PutItemInput{
		TableName: aws.String("ShelfBooks"), Item: item,
	})
	if err != nil {
		log.Printf("本の保存に失敗: %v", err)
	}
	return err
}

// ローカル学習用テーブルから棚の本を探す
func GetBooksByShelfID(shelfID string, db *dynamodb.Client) ([]Book, error) {
	result, err := db.Scan(context.TODO(), &dynamodb.ScanInput{
		TableName:        aws.String("ShelfBooks"),
		FilterExpression: aws.String("shelfId = :shelfId"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":shelfId": &types.AttributeValueMemberS{Value: shelfID},
		},
	})

	if err != nil {
		log.Printf("本の一覧取得に失敗: %v", err)
		return nil, err
	}

	var books []Book

	for _, item := range result.Items {
		var book Book
		err = attributevalue.UnmarshalMap(item, &book)
		if err != nil {
			log.Printf("本のデータ変換に失敗: %v", err)
			return nil, err
		}
		books = append(books, book)
	}
	return books, nil
}

var errBookWriteConflict = errors.New("本または本棚の状態が変わりました")

// 参加状態の確認・本棚の更新番号変更・本の保存をまとめて行う
func (h *Handler) putBook(ctx context.Context, book Book, userID string) error {
	item, err := attributevalue.MarshalMap(book)
	if err != nil {
		return fmt.Errorf("本のデータ変換に失敗: %w", err)
	}

	// 本の保存と同時に棚のbooksRevisionを増やす
	updateShelf := types.TransactWriteItem{Update: &types.Update{
		TableName:           aws.String(h.shelvesTable),
		Key:                 shelfKey(book.ShelfID),
		ConditionExpression: aws.String("attribute_exists(shelfId) AND attribute_not_exists(deletedAt)"),
		UpdateExpression:    aws.String("ADD booksRevision :one"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":one": &types.AttributeValueMemberN{Value: "1"},
		},
	}}
	putBook := types.TransactWriteItem{Put: &types.Put{
		TableName:           aws.String(h.booksTable),
		Item:                item,
		ConditionExpression: aws.String("attribute_not_exists(bookId)"),
	}}
	_, err = h.db.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{
		TransactItems: []types.TransactWriteItem{
			h.checkMembership(book.ShelfID, userID, false),
			updateShelf,
			putBook,
		},
	})
	if isBookWriteConflict(err) {
		return errBookWriteConflict
	}
	if err != nil {
		return fmt.Errorf("本の保存に失敗: %w", err)
	}

	return nil
}

// 本棚テーブルの主キーを作る
func shelfKey(shelfID string) map[string]types.AttributeValue {
	return map[string]types.AttributeValue{"shelfId": &types.AttributeValueMemberS{Value: shelfID}}
}

// 本テーブルの棚IDと本IDの組を作る
func bookKey(shelfID, bookID string) map[string]types.AttributeValue {
	key := shelfKey(shelfID)
	key["bookId"] = &types.AttributeValueMemberS{Value: bookID}
	return key
}

// 書き込み時に参加状態と必要ならowner権限を確認する
func (h *Handler) checkMembership(shelfID, userID string, requireOwner bool) types.TransactWriteItem {
	key := shelfKey(shelfID)
	key["userId"] = &types.AttributeValueMemberS{Value: userID}
	names := map[string]string{"#status": "status"}
	values := map[string]types.AttributeValue{":active": &types.AttributeValueMemberS{Value: "active"}}
	condition := "#status = :active"
	if requireOwner {
		names["#role"] = "role"
		values[":owner"] = &types.AttributeValueMemberS{Value: "owner"}
		condition += " AND #role = :owner"
	}
	return types.TransactWriteItem{ConditionCheck: &types.ConditionCheck{
		TableName:                 aws.String(h.membersTable),
		Key:                       key,
		ConditionExpression:       aws.String(condition),
		ExpressionAttributeNames:  names,
		ExpressionAttributeValues: values,
	}}
}

// 削除前の権限判定に使う本を1件取得する
func (h *Handler) getBook(ctx context.Context, shelfID, bookID string) (*Book, error) {
	result, err := h.db.GetItem(ctx, &dynamodb.GetItemInput{
		TableName:      aws.String(h.booksTable),
		Key:            bookKey(shelfID, bookID),
		ConsistentRead: aws.Bool(true),
	})
	if err != nil {
		return nil, fmt.Errorf("本の取得に失敗: %w", err)
	}
	if len(result.Item) == 0 {
		return nil, nil
	}
	var book Book
	if err := attributevalue.UnmarshalMap(result.Item, &book); err != nil {
		return nil, fmt.Errorf("本のデータ変換に失敗: %w", err)
	}
	return &book, nil
}

// 権限と本棚の状態を再確認して本を削除する
func (h *Handler) deleteBook(ctx context.Context, shelfID, bookID, userID string, owner bool) error {
	deleteItem := &types.Delete{
		TableName:           aws.String(h.booksTable),
		Key:                 bookKey(shelfID, bookID),
		ConditionExpression: aws.String("attribute_exists(bookId)"),
	}
	// owner以外はDB側でも追加者の一致を条件にする
	if !owner {
		deleteItem.ConditionExpression = aws.String("attribute_exists(bookId) AND addedBy = :userID")
		deleteItem.ExpressionAttributeValues = map[string]types.AttributeValue{
			":userID": &types.AttributeValueMemberS{Value: userID},
		}
	}
	_, err := h.db.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{
		TransactItems: []types.TransactWriteItem{
			h.checkMembership(shelfID, userID, owner),
			{ConditionCheck: &types.ConditionCheck{
				TableName:           aws.String(h.shelvesTable),
				Key:                 shelfKey(shelfID),
				ConditionExpression: aws.String("attribute_exists(shelfId) AND attribute_not_exists(deletedAt)"),
			}},
			{Delete: deleteItem},
		},
	})
	if isBookWriteConflict(err) {
		return errBookWriteConflict
	}
	if err != nil {
		return fmt.Errorf("本の削除に失敗: %w", err)
	}
	return nil
}

// 条件不一致と同時更新の競合を判定する
func isBookWriteConflict(err error) bool {
	var conflict *types.TransactionConflictException
	if errors.As(err, &conflict) {
		return true
	}
	var canceled *types.TransactionCanceledException
	if errors.As(err, &canceled) {
		for _, reason := range canceled.CancellationReasons {
			switch aws.ToString(reason.Code) {
			case "ConditionalCheckFailed", "TransactionConflict":
				return true
			}
		}
	}
	return false
}

// 棚IDでQueryし、次ページ用の本IDを返す
func ListShelfBooks(ctx context.Context, db *dynamodb.Client, tableName, shelfID, cursor string, limit int32) ([]Book, *string, error) {
	values := map[string]types.AttributeValue{
		":shelf": &types.AttributeValueMemberS{Value: shelfID},
	}
	condition := "shelfId = :shelf"

	// cursorより後のbookIdを検索条件に加える
	if cursor != "" {
		condition += " AND bookId > :after"
		values[":after"] = &types.AttributeValueMemberS{Value: cursor}
	}

	result, err := db.Query(ctx, &dynamodb.QueryInput{
		TableName:                 aws.String(tableName),
		KeyConditionExpression:    aws.String(condition),
		ExpressionAttributeValues: values,
		ConsistentRead:            aws.Bool(true),
		Limit:                     aws.Int32(limit),
	})
	if err != nil {
		return nil, nil, fmt.Errorf("本の一覧取得に失敗: %w", err)
	}

	books := make([]Book, 0, len(result.Items))
	if len(result.Items) > 0 {
		if err := attributevalue.UnmarshalListOfMaps(result.Items, &books); err != nil {
			return nil, nil, fmt.Errorf("本のデータ変換に失敗: %w", err)
		}
	}
	for i := range books {
		if books[i].Authors == nil {
			books[i].Authors = []string{}
		}
	}

	// 続きがなければnextCursorはnilにする
	if len(result.LastEvaluatedKey) == 0 {
		return books, nil, nil
	}

	last, ok := result.LastEvaluatedKey["bookId"].(*types.AttributeValueMemberS)
	if !ok || last.Value == "" {
		return nil, nil, fmt.Errorf("本一覧の次ページのキーが取得できません")
	}
	return books, &last.Value, nil
}
