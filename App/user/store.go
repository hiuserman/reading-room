package user

import (
	"context"
	"log"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// 本人IDをキーにプロフィールを1件読み取る
func GetUser(
	ctx context.Context,
	db *dynamodb.Client,
	userID string,
	tableName string,
) (*User, error) {
	result, err := db.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(tableName),
		Key: map[string]types.AttributeValue{
			"user_id": &types.AttributeValueMemberS{Value: userID},
		},
	})
	if err != nil {
		log.Printf("プロフィールの取得に失敗: %v", err)
		return nil, err
	}
	// 取得結果が空か確認する
	if len(result.Item) == 0 {
		return nil, nil
	}

	// DynamoDBの属性値をAPIで使うUser構造体に戻す
	var user User
	if err := attributevalue.UnmarshalMap(result.Item, &user); err != nil {
		return nil, err
	}

	return &user, nil
}

// user_idを条件にプロフィールを保存する
func CreateUser(
	ctx context.Context,
	db *dynamodb.Client,
	user User,
	tableName string,
) error {
	item, err := attributevalue.MarshalMap(user)
	if err != nil {
		return err
	}
	_, err = db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName:           aws.String(tableName),
		Item:                item,
		ConditionExpression: aws.String("attribute_not_exists(user_id)"),
	})
	if err != nil {
		log.Printf("プロフィールの保存に失敗: %v", err)
	}
	return err
}
