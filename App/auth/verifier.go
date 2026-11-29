package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
)

var ErrInsufficientScope = errors.New("必要なスコープがありません")

// JWTから読み取るCognito固有の項目と標準項目を持つ
type accessClaims struct {
	TokenUse string `json:"token_use"`
	ClientID string `json:"client_id"`
	Scope    string `json:"scope"`

	jwt.RegisteredClaims
}

// 信頼する発行元・クライアントID・公開鍵を保持する
type CognitoVerifier struct {
	keys          keyfunc.Keyfunc
	issuer        string
	clientID      string
	requiredScope string
}

// 起動時に公開鍵の取得先と検証条件を準備する
func NewCognitoVerifier(ctx context.Context, issuer, clientID, requiredScope string) (*CognitoVerifier, error) {
	issuer = strings.TrimSuffix(issuer, "/")
	clientID = strings.TrimSpace(clientID)
	requiredScope = strings.TrimSpace(requiredScope)

	if issuer == "" || clientID == "" || requiredScope == "" {
		return nil, fmt.Errorf("発行元、クライアントID、必要なスコープを設定してください")
	}

	// issuerは信頼する環境変数から渡す
	// issuerから公開鍵のURLを組み立てる
	jwksURL := issuer + "/.well-known/jwks.json"

	// JWKSの公開鍵を読み込む
	keys, err := keyfunc.NewDefaultCtx(ctx, []string{jwksURL})
	if err != nil {
		return nil, fmt.Errorf("公開鍵の初期化に失敗: %w", err)
	}

	return &CognitoVerifier{
		keys:          keys,
		issuer:        issuer,
		clientID:      clientID,
		requiredScope: requiredScope,
	}, nil
}

// リクエストのJWTを検証し、成功時にsubを本人IDとして返す
func (v *CognitoVerifier) VerifyToken(ctx context.Context, tokenString string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	if err := ctx.Err(); err != nil {
		return "", err
	}

	// JWTの項目をclaimsへ読み込み、公開鍵で署名と標準項目を検証する
	var claims accessClaims

	token, err := jwt.ParseWithClaims(
		tokenString,                             // ヘッダーから取り出したJWT
		&claims,                                 // 検証後のJWTの項目書き込み先
		v.keys.KeyfuncCtx(ctx),                  // 署名確認に使う公開鍵
		jwt.WithValidMethods([]string{"RS256"}), // 署名方式
		jwt.WithIssuer(v.issuer),                // 発行元が設定したcognitoと一致するか確認
		jwt.WithExpirationRequired(),            // 有効期限の項目を必須指定
	)

	if err != nil {
		return "", fmt.Errorf("JWT検証に失敗: %w", err)
	}

	if !token.Valid {
		return "", errors.New("トークンが無効です")
	}

	// token_useがaccessか確認する
	if claims.TokenUse != "access" {
		return "", errors.New("アクセストークンではありません")
	}

	if claims.ClientID != v.clientID {
		return "", errors.New("クライアントIDが一致しません")
	}

	if claims.Subject == "" {
		return "", errors.New("ユーザーIDがありません")
	}

	// scopeは空白区切りなので、一つずつ必要な権限と照合する
	for _, scope := range strings.Fields(claims.Scope) {
		if scope == v.requiredScope {
			return claims.Subject, nil
		}
	}

	return "", ErrInsufficientScope
}
