package record

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/hiuserman/book"
)

// 読書状態を取得
func GetReadingRecord(ctx context.Context, db *dynamodb.Client, tableName, shelfID, userID, bookID string) (*ReadingRecord, error) {
	result, err := db.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(tableName),
		Key: map[string]types.AttributeValue{
			"shelfId":    &types.AttributeValueMemberS{Value: shelfID},
			"userBookId": &types.AttributeValueMemberS{Value: userID + "#" + bookID},
		},
		ConsistentRead: aws.Bool(true),
	})
	if err != nil {
		return nil, fmt.Errorf("読書状態の取得に失敗: %w", err)
	}
	if len(result.Item) == 0 {
		return nil, nil
	}

	var record ReadingRecord
	if err := attributevalue.UnmarshalMap(result.Item, &record); err != nil {
		return nil, fmt.Errorf("読書状態のデータ変換に失敗: %w", err)
	}
	return &record, nil
}

// 読書履歴と投稿を保存する
func SavePostAndRecord(ctx context.Context, db *dynamodb.Client, postsTable, recordsTable, dedupTable string, post PostItem, record ReadingRecord, dedup RequestDeduplicationItem, expectedVersion int64) error {
	postItem, err := attributevalue.MarshalMap(post)
	if err != nil {
		return fmt.Errorf("投稿のデータ変換に失敗: %w", err)
	}
	recordItem, err := attributevalue.MarshalMap(record)
	if err != nil {
		return fmt.Errorf("読書状態のデータ変換に失敗: %w", err)
	}
	dedupItem, err := attributevalue.MarshalMap(dedup)
	if err != nil {
		return fmt.Errorf("リクエスト重複チェックのデータ変換に失敗: %w", err)
	}

	condition := "attribute_not_exists(userBookId)"
	var names map[string]string
	var values map[string]types.AttributeValue

	if expectedVersion > 0 {
		condition = "#version = :expectedVersion"
		names = map[string]string{"#version": "version"}
		values = map[string]types.AttributeValue{
			":expectedVersion": &types.AttributeValueMemberN{Value: fmt.Sprint(expectedVersion)},
		}
	}

	_, err = db.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{
		TransactItems: []types.TransactWriteItem{
			{Put: &types.Put{
				TableName:           aws.String(postsTable),
				Item:                postItem,
				ConditionExpression: aws.String("attribute_not_exists(postKey)"),
			}},
			{Put: &types.Put{
				TableName:                 aws.String(recordsTable),
				Item:                      recordItem,
				ConditionExpression:       aws.String(condition),
				ExpressionAttributeNames:  names,
				ExpressionAttributeValues: values,
			}},
			{Put: &types.Put{
				TableName:           aws.String(dedupTable),
				Item:                dedupItem,
				ConditionExpression: aws.String("attribute_not_exists(scopeKey)"),
			}},
		},
	})
	if err != nil {
		if isRecordWriteConflict(err) {
			return fmt.Errorf("%w: %w", ErrRecordConflict, err)
		}
		return fmt.Errorf("読書状態と投稿の保存に失敗: %w", err)
	}
	return nil
}

// 条件不一致と同時更新の競合を判定する
func isRecordWriteConflict(err error) bool {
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

// 投稿対象の本を取得
func GetShelfBook(ctx context.Context, db *dynamodb.Client, tableName, shelfID, bookID string) (*book.Book, error) {
	result, err := db.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(tableName),
		Key: map[string]types.AttributeValue{
			"shelfId": &types.AttributeValueMemberS{Value: shelfID},
			"bookId":  &types.AttributeValueMemberS{Value: bookID},
		},
		ConsistentRead: aws.Bool(true),
	})
	if err != nil {
		return nil, fmt.Errorf("本の取得に失敗: %w", err)
	}
	if len(result.Item) == 0 {
		return nil, nil
	}

	var found book.Book
	if err := attributevalue.UnmarshalMap(result.Item, &found); err != nil {
		return nil, fmt.Errorf("本のデータ変換に失敗: %w", err)
	}
	return &found, nil
}

func GetRequestDeduplicate(ctx context.Context, db *dynamodb.Client, tableName, scopeKey, requestID string) (*RequestDeduplicationItem, error) {
	result, err := db.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(tableName),
		Key: map[string]types.AttributeValue{
			"scopeKey":  &types.AttributeValueMemberS{Value: scopeKey},
			"requestId": &types.AttributeValueMemberS{Value: requestID},
		},
		ConsistentRead: aws.Bool(true),
	})
	if err != nil {
		return nil, fmt.Errorf("リクエスト重複チェックの取得に失敗: %w", err)
	}
	if len(result.Item) == 0 {
		return nil, nil
	}

	var saved RequestDeduplicationItem
	if err := attributevalue.UnmarshalMap(result.Item, &saved); err != nil {
		return nil, fmt.Errorf("リクエスト重複チェックのデータ変換に失敗: %w", err)
	}
	return &saved, nil
}

// DBから読書状態の一覧を取得する
func ListReadingRecords(ctx context.Context, db *dynamodb.Client, tableName, shelfID, userID, cursor string, limit int32) ([]ReadingRecord, *string, error) {
	prefix := userID + "#"
	input := &dynamodb.QueryInput{
		TableName: aws.String(tableName),
		KeyConditionExpression: aws.String(
			"shelfId = :shelf AND begins_with(userBookId, :prefix)",
		),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":shelf":  &types.AttributeValueMemberS{Value: shelfID},
			":prefix": &types.AttributeValueMemberS{Value: prefix},
		},
		ConsistentRead: aws.Bool(true),
		Limit:          aws.Int32(limit),
	}

	if cursor != "" {
		input.ExclusiveStartKey = map[string]types.AttributeValue{
			"shelfId":    &types.AttributeValueMemberS{Value: shelfID},
			"userBookId": &types.AttributeValueMemberS{Value: prefix + cursor},
		}
	}

	result, err := db.Query(ctx, input)
	if err != nil {
		return nil, nil, fmt.Errorf("読書状態の一覧取得に失敗: %w", err)
	}

	records := make([]ReadingRecord, 0, len(result.Items))
	if err := attributevalue.UnmarshalListOfMaps(result.Items, &records); err != nil {
		return nil, nil, fmt.Errorf("読書状態のデータ変換に失敗: %w", err)
	}

	if len(result.LastEvaluatedKey) == 0 {
		return records, nil, nil
	}
	last, ok := result.LastEvaluatedKey["userBookId"].(*types.AttributeValueMemberS)
	if !ok || !strings.HasPrefix(last.Value, prefix) {
		return nil, nil, fmt.Errorf("読書状態の次ページのキーが不正です")
	}
	next := strings.TrimPrefix(last.Value, prefix)
	return records, &next, nil
}
