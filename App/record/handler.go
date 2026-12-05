package record

import (
	"errors"
	"log"
	"net/http"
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
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "JSONの形式が不正です",
		})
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
