package book

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hiuserman/shelf"
)

// 本のAPIに必要なDB、テーブル名、参加権限の確認処理を持つ
type Handler struct {
	db           *dynamodb.Client
	booksTable   string
	shelvesTable string
	membersTable string
	shelfService *shelf.Service
}

// ローカル学習用の登録APIで使う
func NewHandler(db *dynamodb.Client) *Handler {
	return &Handler{db: db}
}

// ローカル学習用の本登録リクエストを受け付ける
func (h *Handler) CreateBook(c *gin.Context) {
	var input struct {
		Title   string   `json:"title"`
		Authors []string `json:"authors"`
	}

	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "JSONの形式が不正です"})
		return
	}

	newBook := Book{
		ShelfID:   c.Param("shelfID"),
		BookID:    uuid.New().String(),
		Title:     input.Title,
		Authors:   input.Authors,
		CreatedAt: "2023-01-01T00:00:00Z",
	}

	if err := CreateBook(newBook, h.db); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "本を保存できませんでした"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Book created successfully"})
}

// 認証付きAPIに必要な依存関係を受け取る
func NewProtectedHandler(db *dynamodb.Client, booksTable, shelvesTable, membersTable string, shelfService *shelf.Service) *Handler {
	return &Handler{
		db:           db,
		booksTable:   booksTable,
		shelvesTable: shelvesTable,
		membersTable: membersTable,
		shelfService: shelfService,
	}
}

// 参加権限と入力を確認して本を登録する
func (h *Handler) CreateShelfBook(c *gin.Context) {
	userID := c.GetString("userID")
	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "ログインが必要です"})
		return
	}

	shelfID := c.Param("shelfId")
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()

	// 本の登録前に、対象の本棚へ参加しているか確認する
	if _, err := h.shelfService.RequireMember(ctx, shelfID, userID); err != nil {
		writeShelfAccessError(c, err)
		return
	}

	var input struct {
		Title   string   `json:"title"`
		Authors []string `json:"authors"`
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16*1024)
	if err := c.ShouldBindJSON(&input); err != nil {
		var sizeErr *http.MaxBytesError
		if errors.As(err, &sizeErr) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "リクエストが大きすぎます"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "JSONの形式が不正です"})
		return
	}

	title := strings.TrimSpace(input.Title)
	if n := utf8.RuneCountInString(title); n < 1 || n > 200 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "タイトルは1〜200文字で入力してください"})
		return
	}
	if len(input.Authors) > 10 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "著者は10人まで入力できます"})
		return
	}

	// 各著者名の前後の空白を除いて文字数を確認する
	authors := make([]string, 0, len(input.Authors))
	for _, author := range input.Authors {
		author = strings.TrimSpace(author)
		if n := utf8.RuneCountInString(author); n < 1 || n > 100 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "著者名は1〜100文字で入力してください"})
			return
		}
		authors = append(authors, author)
	}

	newBook := Book{
		ShelfID:   shelfID,
		BookID:    uuid.NewString(),
		Title:     title,
		Authors:   authors,
		AddedBy:   &userID,
		CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}

	// 保存時にも参加状態と本棚の状態をトランザクションで確認する
	if err := h.putBook(ctx, newBook, userID); err != nil {
		if errors.Is(err, errBookWriteConflict) {
			c.JSON(http.StatusConflict, gin.H{"error": "本棚の状態が変わりました。開き直してください"})
			return
		}
		log.Printf("本の保存に失敗: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "本の保存結果を確認できませんでした"})
		return
	}

	c.JSON(http.StatusCreated, newBook)
}

// 参加中の本棚の本をページ単位で返す
func (h *Handler) ListBooks(c *gin.Context) {
	userID := c.GetString("userID")
	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "ログインが必要です"})
		return
	}

	shelfID := c.Param("shelfId")
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()

	if _, err := h.shelfService.RequireMember(ctx, shelfID, userID); err != nil {
		writeShelfAccessError(c, err)
		return
	}

	limit, err := strconv.Atoi(c.DefaultQuery("limit", "30"))
	if err != nil || limit < 1 || limit > 30 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "limit は1〜30の整数で指定してください"})
		return
	}

	cursor := c.Query("cursor")
	if cursor != "" {
		id, err := uuid.Parse(cursor)
		if err != nil || id.String() != cursor {
			c.JSON(http.StatusBadRequest, gin.H{"error": "cursorの形式が不正です"})
			return
		}
	}

	// nextCursorがあれば、次のページを取得できる
	books, next, err := ListShelfBooks(ctx, h.db, h.booksTable, shelfID, cursor, int32(limit))
	if err != nil {
		log.Printf("本の一覧取得に失敗: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "本の一覧を取得できませんでした"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"items":      books,
		"nextCursor": next,
	})
}

// 本棚のownerまたはその本の登録者による削除を受け付ける
func (h *Handler) DeleteBook(c *gin.Context) {
	userID := c.GetString("userID")
	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "ログインが必要です"})
		return
	}

	shelfID, bookID := c.Param("shelfId"), c.Param("bookId")
	for _, value := range []string{shelfID, bookID} {
		id, err := uuid.Parse(value)
		if err != nil || id.String() != value {
			c.JSON(http.StatusBadRequest, gin.H{"error": "本棚または本のIDが不正です"})
			return
		}
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()

	membership, err := h.shelfService.RequireMember(ctx, shelfID, userID)
	if err != nil {
		writeShelfAccessError(c, err)
		return
	}
	book, err := h.getBook(ctx, shelfID, bookID)
	if err != nil {
		log.Printf("削除する本の取得に失敗: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "本を取得できませんでした"})
		return
	}
	if book == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "本が見つかりません"})
		return
	}
	// ownerは全員の本を削除でき、それ以外は自分が登録した本だけ削除できる
	owner := membership.Role == "owner"
	if !owner && (book.AddedBy == nil || *book.AddedBy != userID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "この本を削除する権限がありません"})
		return
	}

	if err := h.deleteBook(ctx, shelfID, bookID, userID, owner); err != nil {
		if errors.Is(err, errBookWriteConflict) {
			c.JSON(http.StatusConflict, gin.H{"error": "本または本棚の状態が変わりました。一覧を更新してください"})
			return
		}
		log.Printf("本の削除に失敗: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "本の削除結果を確認できませんでした"})
		return
	}

	c.Status(http.StatusNoContent)
}

// 本棚の参加確認エラーをHTTP応答へ変換する
func writeShelfAccessError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, shelf.ErrForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": "この本棚には参加していません"})
	case errors.Is(err, shelf.ErrShelfNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "本棚が見つかりません"})
	default:
		log.Printf("参加権限の確認に失敗: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "参加権限を確認できませんでした"})
	}
}
