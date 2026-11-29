package shelf

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// 本棚と、その作成者の参加情報をまとめて保存する
func CreateShelfWithOwner(ctx context.Context, db *dynamodb.Client, shelvesTable string, membersTable string, shelf Shelf) error {
	// 作成者を、この本棚のownerとして登録する
	owner := Membership{
		ShelfID:  shelf.ShelfID,
		UserID:   shelf.CreatedBy,
		Role:     "owner",
		Status:   "active",
		JoinedAt: shelf.CreatedAt,
	}

	shelfItem, err := attributevalue.MarshalMap(shelf)
	if err != nil {
		return fmt.Errorf("本棚のデータ変換に失敗: %w", err)
	}

	ownerItem, err := attributevalue.MarshalMap(owner)
	if err != nil {
		return fmt.Errorf("参加情報のデータ変換に失敗: %w", err)
	}

	// 本棚本体を保存する取引項目を作る
	putShelf := types.TransactWriteItem{
		Put: &types.Put{
			TableName:           aws.String(shelvesTable),
			Item:                shelfItem,
			ConditionExpression: aws.String("attribute_not_exists(shelfId)"),
		},
	}

	// 作成者のowner参加情報を保存する取引項目を作る
	putOwner := types.TransactWriteItem{
		Put: &types.Put{
			TableName:           aws.String(membersTable),
			Item:                ownerItem,
			ConditionExpression: aws.String("attribute_not_exists(shelfId) AND attribute_not_exists(userId)"),
		},
	}

	// トランザクションでまとめて保存する
	_, err = db.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{
		TransactItems: []types.TransactWriteItem{
			putShelf,
			putOwner,
		},
	})

	if err != nil {
		return fmt.Errorf("本棚と参加情報の保存に失敗: %w", err)
	}
	return nil
}

// 本棚を1件取得し、削除日時を確認する
func GetShelf(ctx context.Context, db *dynamodb.Client, tableName string, shelfID string) (*Shelf, error) {
	result, err := db.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(tableName),
		Key: map[string]types.AttributeValue{
			"shelfId": &types.AttributeValueMemberS{Value: shelfID},
		},
		ConsistentRead: aws.Bool(true),
	})
	if err != nil {
		return nil, fmt.Errorf("本棚の取得に失敗: %w", err)
	}

	if len(result.Item) == 0 {
		return nil, nil
	}

	var shelf Shelf
	if err := attributevalue.UnmarshalMap(result.Item, &shelf); err != nil {
		return nil, fmt.Errorf("本棚のデータ変換に失敗: %w", err)
	}
	if shelf.DeletedAt != nil {
		return nil, nil
	}

	return &shelf, nil
}

// 指定ユーザーの本棚への参加情報を取得
func GetMembership(ctx context.Context, db *dynamodb.Client, tableName string, shelfID string, userID string) (*Membership, error) {
	result, err := db.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(tableName),
		Key: map[string]types.AttributeValue{
			"shelfId": &types.AttributeValueMemberS{Value: shelfID},
			"userId":  &types.AttributeValueMemberS{Value: userID},
		},
		ConsistentRead: aws.Bool(true),
	})
	if err != nil {
		return nil, fmt.Errorf("参加情報の取得に失敗: %w", err)
	}

	if len(result.Item) == 0 {
		return nil, nil
	}

	var membership Membership
	if err := attributevalue.UnmarshalMap(result.Item, &membership); err != nil {
		return nil, fmt.Errorf("参加情報のデータ変換に失敗: %w", err)
	}

	return &membership, nil
}

// ShelfIDを指定してその棚の参加情報をまとめて取得
func ListMemberships(ctx context.Context, db *dynamodb.Client, tableName string, shelfID string) ([]Membership, error) {
	input := &dynamodb.QueryInput{
		TableName:              aws.String(tableName),
		KeyConditionExpression: aws.String("shelfId = :shelfId"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":shelfId": &types.AttributeValueMemberS{Value: shelfID},
		},
		ConsistentRead: aws.Bool(true),
	}

	// 参加者が複数ページに分かれても全件読み取る
	paginator := dynamodb.NewQueryPaginator(db, input)
	members := make([]Membership, 0)

	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("参加者一覧の取得に失敗: %w", err)
		}

		var batch []Membership
		if err := attributevalue.UnmarshalListOfMaps(page.Items, &batch); err != nil {
			return nil, fmt.Errorf("参加情報の変換に失敗: %w", err)
		}

		members = append(members, batch...)
	}

	return members, nil
}

// 参加棚IDを１ページ取得する関数
func ListShelfIDsByUser(ctx context.Context, db *dynamodb.Client, tableName string, userID string, limit int32, afterShelfID string) ([]string, string, error) {
	input := &dynamodb.QueryInput{
		TableName:              aws.String(tableName),
		IndexName:              aws.String("userId-shelfId-index"),
		KeyConditionExpression: aws.String("userId = :userId"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":userId": &types.AttributeValueMemberS{Value: userID},
		},
		Limit: aws.Int32(limit),
	}

	// 続きの取得では前ページの最後のキーから再開する
	if afterShelfID != "" {
		input.ExclusiveStartKey = map[string]types.AttributeValue{
			"userId":  &types.AttributeValueMemberS{Value: userID},
			"shelfId": &types.AttributeValueMemberS{Value: afterShelfID},
		}
	}

	result, err := db.Query(ctx, input)
	if err != nil {
		return nil, "", fmt.Errorf("参加棚の検索に失敗: %w", err)
	}

	var memberships []Membership
	if err := attributevalue.UnmarshalListOfMaps(result.Items, &memberships); err != nil {
		return nil, "", fmt.Errorf("参加棚のデータ変換に失敗: %w", err)
	}

	shelfIDs := make([]string, 0, len(memberships))
	for _, membership := range memberships {
		shelfIDs = append(shelfIDs, membership.ShelfID)
	}

	if len(result.LastEvaluatedKey) == 0 {
		return shelfIDs, "", nil
	}

	last, ok := result.LastEvaluatedKey["shelfId"].(*types.AttributeValueMemberS)
	if !ok || last.Value == "" {
		return nil, "", fmt.Errorf("参加棚の続きのキーを取得できませんでした")
	}

	return shelfIDs, last.Value, nil
}

// 1件だけ数えて、棚が空かどうか確認する
func shelfHasBooks(ctx context.Context, db *dynamodb.Client, booksTable, shelfID string) (bool, error) {
	result, err := db.Query(ctx, &dynamodb.QueryInput{
		TableName:              aws.String(booksTable),
		KeyConditionExpression: aws.String("shelfId = :shelf"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":shelf": &types.AttributeValueMemberS{Value: shelfID},
		},
		ConsistentRead: aws.Bool(true),
		Limit:          aws.Int32(1),
		Select:         types.SelectCount,
	})
	if err != nil {
		return false, fmt.Errorf("棚に残っている本の確認に失敗: %w", err)
	}
	return result.Count > 0, nil
}

// owner権限と本棚の状態を再確認して削除印を付ける
func markShelfDeleted(
	ctx context.Context,
	db *dynamodb.Client,
	shelvesTable, membersTable string,
	shelf *Shelf,
	membership *Membership,
	deletedAt string,
) error {
	// 削除直前にもownerの参加状態を条件として確認する
	ownerCheck := types.TransactWriteItem{
		ConditionCheck: &types.ConditionCheck{
			TableName: aws.String(membersTable),
			Key: map[string]types.AttributeValue{
				"shelfId": &types.AttributeValueMemberS{Value: shelf.ShelfID},
				"userId":  &types.AttributeValueMemberS{Value: membership.UserID},
			},
			ConditionExpression: aws.String("#role = :owner AND #status = :active"),
			ExpressionAttributeNames: map[string]string{
				"#role":   "role",
				"#status": "status",
			},
			ExpressionAttributeValues: map[string]types.AttributeValue{
				":owner":  &types.AttributeValueMemberS{Value: "owner"},
				":active": &types.AttributeValueMemberS{Value: "active"},
			},
		},
	}

	// 本を追加する処理は booksRevision を同時に増やす
	// booksRevisionを条件にして、空棚の確認後に追加された本を検知する
	condition := "attribute_exists(shelfId) AND attribute_not_exists(deletedAt)"
	values := map[string]types.AttributeValue{
		":deletedAt": &types.AttributeValueMemberS{Value: deletedAt},
	}
	if shelf.BooksRevision == nil {
		condition += " AND attribute_not_exists(booksRevision)"
	} else {
		condition += " AND booksRevision = :revision"
		values[":revision"] = &types.AttributeValueMemberN{Value: strconv.FormatInt(*shelf.BooksRevision, 10)}
	}
	updateShelf := types.TransactWriteItem{
		Update: &types.Update{
			TableName: aws.String(shelvesTable),
			Key: map[string]types.AttributeValue{
				"shelfId": &types.AttributeValueMemberS{Value: shelf.ShelfID},
			},
			UpdateExpression:          aws.String("SET deletedAt = :deletedAt"),
			ConditionExpression:       aws.String(condition),
			ExpressionAttributeValues: values,
		},
	}

	// 権限確認と削除印の更新を一つのトランザクションにする
	_, err := db.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{
		TransactItems: []types.TransactWriteItem{ownerCheck, updateShelf},
	})
	if err == nil {
		return nil
	}
	var conflict *types.TransactionConflictException
	if errors.As(err, &conflict) {
		return ErrShelfChanged
	}
	var canceled *types.TransactionCanceledException
	if errors.As(err, &canceled) {
		for i, reason := range canceled.CancellationReasons {
			switch aws.ToString(reason.Code) {
			case "ConditionalCheckFailed":
				if i == 0 {
					return ErrShelfOwnerRequired
				}
				return ErrShelfChanged
			case "TransactionConflict":
				return ErrShelfChanged
			}
		}
	}
	return fmt.Errorf("本棚の削除に失敗: %w", err)
}
