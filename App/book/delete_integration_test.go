package book_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hiuserman/book"
	"github.com/hiuserman/shelf"
)

// 実際の条件式とトランザクションを、検証専用のDynamoDB Localで確認する。
func TestBookAndShelfDeletion(t *testing.T) {
	endpoint := os.Getenv("TEST_DYNAMODB_ENDPOINT")
	if endpoint == "" {
		t.Skip("TEST_DYNAMODB_ENDPOINT に検証用の DynamoDB Local を指定してください")
	}
	if !strings.HasPrefix(endpoint, "http://") {
		t.Fatal("検証用の HTTP エンドポイントを指定してください")
	}
	db := dynamodb.New(dynamodb.Options{
		Region:       "ap-northeast-1",
		BaseEndpoint: aws.String(endpoint),
		Credentials:  credentials.NewStaticCredentialsProvider("local", "local", ""),
	})
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	prefix := "deletion-test-" + uuid.NewString()
	shelvesTable, membersTable, booksTable := prefix+"-shelves", prefix+"-members", prefix+"-books"
	createTestTable(t, ctx, db, shelvesTable, "shelfId")
	createTestTable(t, ctx, db, membersTable, "shelfId", "userId")
	createTestTable(t, ctx, db, booksTable, "shelfId", "bookId")

	shelfService := shelf.NewService(db, shelvesTable, membersTable, "unused")
	shelfHandler := shelf.NewHandler(shelfService, booksTable)
	bookHandler := book.NewProtectedHandler(db, booksTable, shelvesTable, membersTable, shelfService)
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("userID", c.GetHeader("X-Test-User")) })
	router.DELETE("/shelves/:shelfId", shelfHandler.DeleteShelf)
	router.POST("/shelves/:shelfId/books", bookHandler.CreateShelfBook)
	router.GET("/shelves/:shelfId/books", bookHandler.ListBooks)
	router.DELETE("/shelves/:shelfId/books/:bookId", bookHandler.DeleteBook)

	newShelf := func(t *testing.T) string {
		t.Helper()
		id := uuid.NewString()
		value := shelf.Shelf{ShelfID: id, Name: "検証用", CreatedBy: "owner"}
		if err := shelf.CreateShelfWithOwner(ctx, db, shelvesTable, membersTable, value); err != nil {
			t.Fatal(err)
		}
		return "/shelves/" + id
	}
	request := func(method, path, userID, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("X-Test-User", userID)
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(rec, req)
		return rec
	}
	assertStatus := func(t *testing.T, rec *httptest.ResponseRecorder, status int) {
		t.Helper()
		if rec.Code != status {
			t.Fatalf("status = %d, want %d: %s", rec.Code, status, rec.Body.String())
		}
	}
	t.Run("参加権限と空の棚の削除", func(t *testing.T) {
		path := newShelf(t)
		shelfID := strings.TrimPrefix(path, "/shelves/")
		member := shelf.Membership{ShelfID: shelfID, UserID: "member", Role: "member", Status: "active"}
		item, err := attributevalue.MarshalMap(member)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.PutItem(ctx, &dynamodb.PutItemInput{TableName: aws.String(membersTable), Item: item}); err != nil {
			t.Fatal(err)
		}
		assertStatus(t, request(http.MethodDelete, path, "", ""), http.StatusUnauthorized)
		assertStatus(t, request(http.MethodDelete, path, "member", ""), http.StatusForbidden)

		assertStatus(t, request(http.MethodPost, path+"/books", "owner", `{"title":"オーナーの本"}`), http.StatusCreated)
		assertStatus(t, request(http.MethodPost, path+"/books", "member", `{"title":"メンバーの本"}`), http.StatusCreated)
		books, _, err := book.ListShelfBooks(ctx, db, booksTable, shelfID, "", 30)
		if err != nil || len(books) != 2 {
			t.Fatalf("books = %v, err = %v", books, err)
		}
		blocked := request(http.MethodDelete, path, "owner", "")
		assertStatus(t, blocked, http.StatusConflict)
		if !strings.Contains(blocked.Body.String(), "SHELF_NOT_EMPTY") {
			t.Fatal(blocked.Body.String())
		}
		for _, item := range books {
			bookPath := path + "/books/" + item.BookID
			assertStatus(t, request(http.MethodDelete, bookPath, "outsider", ""), http.StatusForbidden)
			if item.AddedBy == nil {
				t.Fatal("登録者が保存されていません")
			}
			if *item.AddedBy == "owner" {
				assertStatus(t, request(http.MethodDelete, bookPath, "member", ""), http.StatusForbidden)
				assertStatus(t, request(http.MethodDelete, bookPath, "owner", ""), http.StatusNoContent)
			} else {
				assertStatus(t, request(http.MethodDelete, bookPath, "member", ""), http.StatusNoContent)
			}
			assertStatus(t, request(http.MethodDelete, bookPath, "owner", ""), http.StatusNotFound)
		}
		assertStatus(t, request(http.MethodDelete, path, "owner", ""), http.StatusNoContent)
		assertStatus(t, request(http.MethodGet, path+"/books", "owner", ""), http.StatusNotFound)
		assertStatus(t, request(http.MethodPost, path+"/books", "owner", `{"title":"削除後の追加"}`), http.StatusNotFound)
	})

	t.Run("本の追加と棚の削除が同時でも本が孤立しない", func(t *testing.T) {
		for i := 0; i < 5; i++ {
			path := newShelf(t)
			start := make(chan struct{})
			add, remove := make(chan *httptest.ResponseRecorder, 1), make(chan *httptest.ResponseRecorder, 1)
			go func() { <-start; add <- request(http.MethodPost, path+"/books", "owner", `{"title":"同時操作"}`) }()
			go func() { <-start; remove <- request(http.MethodDelete, path, "owner", "") }()
			close(start)
			added, removed := <-add, <-remove
			if added.Code == http.StatusCreated && removed.Code == http.StatusNoContent {
				t.Fatal("本が追加された棚を削除できてしまった")
			}
			if removed.Code == http.StatusNoContent {
				books, _, err := book.ListShelfBooks(ctx, db, booksTable, strings.TrimPrefix(path, "/shelves/"), "", 30)
				if err != nil || len(books) != 0 {
					t.Fatalf("削除済みの本棚に本が残った: %v, %v", books, err)
				}
			} else if removed.Code != http.StatusConflict {
				t.Fatalf("予期しない棚削除のステータス: %d %s", removed.Code, removed.Body.String())
			}
		}
	})
}

func createTestTable(t *testing.T, ctx context.Context, db *dynamodb.Client, name string, keys ...string) {
	t.Helper()
	input := &dynamodb.CreateTableInput{TableName: aws.String(name), BillingMode: types.BillingModePayPerRequest}
	for i, key := range keys {
		input.AttributeDefinitions = append(input.AttributeDefinitions, types.AttributeDefinition{
			AttributeName: aws.String(key), AttributeType: types.ScalarAttributeTypeS,
		})
		keyType := types.KeyTypeHash
		if i == 1 {
			keyType = types.KeyTypeRange
		}
		input.KeySchema = append(input.KeySchema, types.KeySchemaElement{AttributeName: aws.String(key), KeyType: keyType})
	}
	if _, err := db.CreateTable(ctx, input); err != nil {
		t.Fatal(fmt.Errorf("検証テーブルの作成に失敗: %w", err))
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := db.DeleteTable(cleanupCtx, &dynamodb.DeleteTableInput{TableName: aws.String(name)}); err != nil {
			t.Errorf("検証テーブルの削除に失敗: %v", err)
		}
	})
}
