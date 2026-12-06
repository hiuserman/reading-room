package record

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"
	"uuid"

	"github.com/gin-gonic/gin"
	"github.com/hiuserman/shelf"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// 投稿の作成
func (h *Handler) CreatePost(c *gin.Context) {
	userID := c.GetString("userID")
	shelfID := c.Param("shelfId")

	var input CreatePostInput

	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "ログインが必要です",
		})
		return
	}
	requestID, err := uuid.Parse(c.GetHeader("Idempotency-Key"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Idempotency-KeyはUUIDで指定してください",
		})
		return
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

	post, readingRecord, err := h.service.CreatePost(c.Request.Context(), shelfID, userID, requestID.String(), input)
	if err != nil {
		status := http.StatusServiceUnavailable
		message := "サービスでエラーが発生しました"
		switch {
		case errors.Is(err, ErrInvalidPost):
			status = http.StatusBadRequest
			message = "投稿内容が不正です"
		case errors.Is(err, shelf.ErrUnauthorized):
			status = http.StatusUnauthorized
			message = "ログインが必要です"
		case errors.Is(err, shelf.ErrForbidden):
			status = http.StatusForbidden
			message = "この本棚には参加していません"
		case errors.Is(err, shelf.ErrShelfNotFound):
			status = http.StatusNotFound
			message = "本棚が見つかりません"
		case errors.Is(err, ErrBookNotFound):
			status = http.StatusNotFound
			message = "本が見つかりません"
		case errors.Is(err, ErrRecordConflict):
			status = http.StatusConflict
			message = "読書状態が更新されています"
		case errors.Is(err, ErrIdempotencyConflict):
			status = http.StatusConflict
			message = "同じリクエストが既に処理されています"
		default:
			log.Printf("読書投稿に失敗: %v", err)
		}

		c.JSON(status, gin.H{
			"error": message,
		})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"post":          post,
		"readingRecord": readingRecord,
	})
}

func (h *Handler) ListReadingRecords(c *gin.Context) {
	userID := c.GetString("userID")
	shelfID := c.Param("shelfId")

	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "ログインが必要です",
		})
		return
	}

	limit, err := strconv.Atoi(c.DefaultQuery("limit", "30"))
	if err != nil || limit < 1 || limit > 30 {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "limit は1〜30の整数で指定してください",
		})
		return
	}

	cursor := c.Query("cursor")
	if cursor != "" {
		id, err := uuid.Parse(cursor)
		if err != nil || id.String() != cursor {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": "cursorはUUIDで指定してください",
			})
			return
		}
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()

	records, nextCursor, err := h.service.ListReadingForMember(ctx, shelfID, userID, cursor, int32(limit))

	if err != nil {
		switch {
		case errors.Is(err, shelf.ErrUnauthorized):
			c.JSON(http.StatusUnauthorized, gin.H{"error": "ログインが必要です"})
		case errors.Is(err, shelf.ErrForbidden):
			c.JSON(http.StatusForbidden, gin.H{"error": "この本棚には参加していません"})
		case errors.Is(err, shelf.ErrShelfNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "本棚が見つかりません"})
		default:
			log.Printf("読書状態の一覧取得に失敗: %v", err)
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "読書状態の一覧を取得できませんでした"})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"items":      records,
		"nextCursor": nextCursor,
	})
}
