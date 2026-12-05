package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/gin-gonic/gin"
	"github.com/hiuserman/auth"
	"github.com/hiuserman/book"
	"github.com/hiuserman/record"
	"github.com/hiuserman/shelf"
	"github.com/hiuserman/user"
)

func main() {
	// Ginのルーターを作り、全APIに共通する /api を設定する
	router := gin.Default()
	router.HandleMethodNotAllowed = true // urlが存在してもhttpメソッドが違う時に 405 を返す
	api := router.Group("/api")

	// 認証なしで応答するヘルスチェックを登録する
	api.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":  "ok",
			"message": "Hello, World!",
		})
	})

	// Lambda実行環境ではAWS_LAMBDA_RUNTIME_APIが設定される
	isLambda := os.Getenv("AWS_LAMBDA_RUNTIME_API") != ""

	if !isLambda {
		// ローカルではDynamoDB Localと学習用の登録APIを使う
		db := dynamodb.New(dynamodb.Options{
			Region:       "ap-northeast-1",
			BaseEndpoint: aws.String("http://dynamodb-local:8000"),
			Credentials: credentials.NewStaticCredentialsProvider(
				"local", "local", "",
			),
		})
		bookHandler := book.NewHandler(db)
		api.POST("/shelves/:shelfID/books", bookHandler.CreateBook)
	} else {
		// Lambdaでは実行ロールなどからAWS SDKの設定を読み込む
		cfg, err := config.LoadDefaultConfig(context.Background())
		if err != nil {
			log.Fatalf("AWS SDKの設定を読み込めませんでした: %v", err)
		}

		// AWS SDKの設定からDynamoDBクライアントを作る
		db := dynamodb.NewFromConfig(cfg)

		// 必須のテーブル名を環境変数から取得する
		requiredEnv := func(name string) string {
			value := os.Getenv(name)
			if value == "" {
				log.Fatalf("環境変数 %s が設定されていません", name)
			}
			return value
		}

		usersTable := requiredEnv("USERS_TABLE_NAME")
		shelvesTable := requiredEnv("SHELVES_TABLE_NAME")
		membersTable := requiredEnv("MEMBERS_TABLE_NAME")
		booksTable := requiredEnv("BOOKS_TABLE_NAME")
		postsTable := requiredEnv("READING_POSTS_TABLE_NAME")
		recordsTable := requiredEnv("READING_RECORDS_TABLE_NAME")
		dedupTable := requiredEnv("REQUEST_DEDUP_TABLE_NAME")

		// 検証器は起動時に一度作り、各リクエストで共有する
		authCtx, cancelAuth := context.WithCancel(context.Background())
		defer cancelAuth() // main関数抜ける前にキャンセル

		verifier, err := auth.NewCognitoVerifier(
			authCtx,
			os.Getenv("COGNITO_ISSUER"),
			os.Getenv("COGNITO_CLIENT_ID"),
			os.Getenv("COGNITO_REQUIRED_SCOPE"),
		)
		if err != nil {
			log.Fatalf("Cognitoのトークン検証を初期化できませんでした: %v", err)
		}

		// HTTP受付のHandlerへ、DBと本棚の業務処理を渡す
		userHandler := user.NewHandler(db, usersTable)
		shelfService := shelf.NewService(db, shelvesTable, membersTable, usersTable)
		shelfHandler := shelf.NewHandler(shelfService, booksTable)
		bookHandler := book.NewProtectedHandler(db, booksTable, shelvesTable, membersTable, shelfService)
		recordService := record.NewService(db, shelfService, booksTable, postsTable, recordsTable, dedupTable)
		recordHandler := record.NewHandler(recordService)

		// このグループのルートはHandlerより先に認証を通る
		protected := api.Group("")
		protected.Use(auth.Middleware(verifier))

		protected.GET("/me", userHandler.GetMe)
		protected.POST("/me", userHandler.CreateMe)
		protected.POST("/shelves", shelfHandler.CreateShelf)
		protected.GET("/shelves/:shelfId", shelfHandler.GetShelf)
		protected.DELETE("/shelves/:shelfId", shelfHandler.DeleteShelf)
		protected.GET("/shelves", shelfHandler.ListShelves)
		protected.POST("/shelves/:shelfId/books", bookHandler.CreateShelfBook)
		protected.GET("/shelves/:shelfId/books", bookHandler.ListBooks)
		protected.DELETE("/shelves/:shelfId/books/:bookId", bookHandler.DeleteBook)
		protected.POST("/shelves/:shelfId/posts", recordHandler.CreatePost)
		protected.GET("/shelves/:shelfId/reading", recordHandler.ListReadingRecords)
	}

	log.Println("Ginサーバーをポート8080で起動します")

	if err := router.Run(":8080"); err != nil {
		log.Fatalf("Ginサーバーの起動に失敗: %v", err)
	}
}
