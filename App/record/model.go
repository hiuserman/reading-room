package record

// 読書状態のモデル
type ReadingRecord struct {
	ShelfID    string `json:"shelfId" dynamodbav:"shelfId"`
	UserBookID string `json:"-" dynamodbav:"userBookId"`
	BookID     string `json:"bookId" dynamodbav:"bookId"`
	UserID     string `json:"userId" dynamodbav:"userId"`
	// 読書状態
	Status string `json:"status" dynamodbav:"status"`
	// 最後に読んだ日時
	UpdatedAt string `json:"updatedAt" dynamodbav:"updatedAt"`
	// 読了日時
	FinishedAt *string `json:"finishedAt" dynamodbav:"finishedAt"`
	// 読書状態のバージョン番号
	Version int64 `json:"version" dynamodbav:"version"`
}

// POST /posts で受け取る内容
type CreatePostInput struct {
	BookID string `json:"bookId"`
	Status string `json:"status"`
	// 投稿内容
	Comment string `json:"comment"`
	// ネタバレを含むかどうか
	ContainsSpoiler bool `json:"containsSpoiler"`
	// 読書状態のバージョン番号
	ExpectedVersion *int64 `json:"expectedVersion"`
}

// ReadingPosts テーブルに保存する投稿
type PostItem struct {
	ShelfID         string `json:"shelfId" dynamodbav:"shelfId"`
	PostKey         string `json:"postKey" dynamodbav:"postKey"`
	PostID          string `json:"postId" dynamodbav:"postId"`
	BookID          string `json:"bookId" dynamodbav:"bookId"`
	UserID          string `json:"userId" dynamodbav:"userId"`
	Status          string `json:"status" dynamodbav:"status"`
	Comment         string `json:"comment" dynamodbav:"comment"`
	ContainsSpoiler bool   `json:"containsSpoiler" dynamodbav:"containsSpoiler"`
	CreatedAt       string `json:"createdAt" dynamodbav:"createdAt"`
}
