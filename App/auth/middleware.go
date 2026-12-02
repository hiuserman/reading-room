package auth

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// トークンを検証し、本人のユーザーIDを返す役割を表す
type Verifier interface {
	VerifyToken(ctx context.Context, token string) (string, error)
}

// 起動時に検証器を受け取り、リクエストごとに動く関数を返す
func Middleware(verifier Verifier) gin.HandlerFunc {
	return func(c *gin.Context) { // クロージャ
		// ヘッダーを読む
		Header := c.GetHeader("Authorization")
		parts := strings.Fields(Header)

		// AuthorizationヘッダーのBearer形式を確認する
		if len(parts) != 2 || parts[0] != "Bearer" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": "ログインが必要です",
			})
			return
		}

		// トークンを検証
		userID, err := verifier.VerifyToken(c.Request.Context(), parts[1])
		if err != nil || userID == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": "トークンが無効です",
			})
			return
		}
		// 後続のハンドラーが本人IDを取り出せるように保存する
		c.Set("userID", userID)
		c.Next() //次の処理へ
	}
}
