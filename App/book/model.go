package book

// 本のAPI応答とDynamoDB保存に使う
type Book struct {
	ShelfID   string   `json:"shelfId" dynamodbav:"shelfId"`
	BookID    string   `json:"bookId" dynamodbav:"bookId"`
	Title     string   `json:"title" dynamodbav:"title"`
	Authors   []string `json:"authors" dynamodbav:"authors"`
	CreatedAt string   `json:"createdAt" dynamodbav:"createdAt"`
	AddedBy   *string  `json:"addedBy" dynamodbav:"addedBy"`
	CoverURL  *string  `json:"coverUrl" dynamodbav:"coverUrl"`
}
