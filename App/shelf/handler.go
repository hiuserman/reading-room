package shelf

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// 本棚APIのHTTP処理をServiceへつなぐ
type Handler struct {
	service    *Service
	booksTable string
}

func NewHandler(service *Service, booksTable string) *Handler {
	return &Handler{service: service, booksTable: booksTable}
}

// 入力を検証し、作成結果を201で返す
func (h *Handler) CreateShelf(c *gin.Context) {
	// auth.Middlewareが設定した本人IDを使う
	userID := c.GetString("userID")
	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "ログインが必要です",
		})
		return
	}

	var input struct {
		Name string `json:"name"`
	}

	// 読み込むJSONを4KiBまでに制限する
	c.Request.Body = http.MaxBytesReader(
		c.Writer,
		c.Request.Body,
		4096,
	)

	if err := c.ShouldBindJSON(&input); err != nil {
		var sizeErr *http.MaxBytesError
		if errors.As(err, &sizeErr) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{
				"error": "リクエストが大きすぎます",
			})
			return
		}

		c.JSON(http.StatusBadRequest, gin.H{
			"error": "JSONの形式が不正です",
		})
		return
	}

	ctx, cancel := context.WithTimeout(
		c.Request.Context(),
		3*time.Second,
	)
	defer cancel()

	// 登録済みプロフィールの確認とDB保存はService
	created, err := h.service.CreateShelf(ctx, userID, input.Name)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidShelfName):
			c.JSON(http.StatusBadRequest, gin.H{
				"error": "本棚名は1〜60文字で入力してください",
			})
		case errors.Is(err, ErrUnauthorized):
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "ログインが必要です",
			})
		case errors.Is(err, ErrProfileRequired):
			c.JSON(http.StatusForbidden, gin.H{
				"error": "先にプロフィールを登録してください",
			})
		default:
			log.Printf("本棚の作成に失敗: %v", err)
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"error": "本棚の保存結果を確認できませんでした",
			})
		}
		return
	}

	c.JSON(http.StatusCreated, created)
}

// 参加中の本棚だけを取得する
func (h *Handler) GetShelf(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()

	shelfID := c.Param("shelfId")
	userID := c.GetString("userID")

	detail, err := h.service.GetShelfForMember(ctx, shelfID, userID)
	if err != nil {
		switch {
		case errors.Is(err, ErrUnauthorized):
			c.JSON(http.StatusUnauthorized, gin.H{"error": "ログインが必要です"})
		case errors.Is(err, ErrForbidden):
			c.JSON(http.StatusForbidden, gin.H{"error": "この本棚には参加していません"})
		case errors.Is(err, ErrShelfNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "本棚が見つかりません"})
		default:
			log.Printf("本棚の取得に失敗: %v", err)
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "本棚を取得できませんでした"})
		}
		return
	}

	c.JSON(http.StatusOK, detail)
}

// 本人が参加する本棚をページ単位で返す
func (h *Handler) ListShelves(c *gin.Context) {
	userID := c.GetString("userID")
	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "ログインが必要です"})
		return
	}

	limit, err := strconv.Atoi(c.DefaultQuery("limit", "30"))
	if err != nil || limit < 1 || limit > 30 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "limit は1〜30の整数で指定してください"})
		return
	}

	// 前ページの最後の本棚IDを表す
	cursor := c.Query("cursor")
	if cursor != "" {
		id, err := uuid.Parse(cursor)
		if err != nil || id.String() != cursor {
			c.JSON(http.StatusBadRequest, gin.H{"error": "cursorの形式が不正です"})
			return
		}
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()

	result, err := h.service.ListShelvesForMember(ctx, userID, int32(limit), cursor)
	if err != nil {
		log.Printf("参加棚一覧の取得に失敗: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "参加棚一覧を取得できませんでした"})
		return
	}

	c.JSON(http.StatusOK, result)
}

// オーナーによる空の本棚の削除を受け付ける
func (h *Handler) DeleteShelf(c *gin.Context) {
	userID := c.GetString("userID")
	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "ログインが必要です"})
		return
	}
	shelfID := c.Param("shelfId")
	id, err := uuid.Parse(shelfID)
	if err != nil || id.String() != shelfID {
		c.JSON(http.StatusBadRequest, gin.H{"error": "本棚IDが不正です"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()

	// 権限・空棚・同時更新の確認はServiceとStoreで行う
	err = h.service.DeleteShelf(ctx, shelfID, userID, h.booksTable)
	switch {
	case err == nil:
		c.Status(http.StatusNoContent)
	case errors.Is(err, ErrForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": "この本棚には参加していません"})
	case errors.Is(err, ErrShelfOwnerRequired):
		c.JSON(http.StatusForbidden, gin.H{"error": "オーナーだけが本棚を削除できます"})
	case errors.Is(err, ErrShelfNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "本棚が見つかりません"})
	case errors.Is(err, ErrShelfNotEmpty):
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{
			"code":    "SHELF_NOT_EMPTY",
			"message": "本棚の本をすべて削除してから、本棚を削除してください。",
		}})
	case errors.Is(err, ErrShelfChanged):
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{
			"code":    "SHELF_CHANGED",
			"message": "本棚の状態が変わりました。一覧を更新して確認してください。",
		}})
	default:
		log.Printf("本棚の削除に失敗: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "本棚の削除結果を確認できませんでした"})
	}
}
