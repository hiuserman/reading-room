package user

// プロフィールのAPI応答とDynamoDB保存に使う
type User struct {
	UserID      string `json:"user_id" dynamodbav:"user_id"`
	DisplayName string `json:"display_name" dynamodbav:"display_name"`
	CreatedAt   string `json:"created_at" dynamodbav:"created_at"`
}
