package record

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/hiuserman/shelf"
)

// 読書状態と投稿に関するビジネスロジック
type Service struct {
	db           *dynamodb.Client
	shelfService *shelf.Service
	booksTable   string
	postsTable   string
	recordsTable string
	dedupTable   string
}

var (
	ErrBookNotFound        = errors.New("本が見つかりません")
	ErrRecordConflict      = errors.New("読書状態が更新されています")
	ErrInvalidPost         = errors.New("投稿内容が不正です")
	ErrIdempotencyConflict = errors.New("同じリクエストが既に処理されています")
)

// Serviceのコンストラクタ
func NewService(
	db *dynamodb.Client,
	shelfService *shelf.Service,
	booksTable, postsTable, recordsTable, dedupTable string,
) *Service {
	return &Service{
		db:           db,
		shelfService: shelfService,
		booksTable:   booksTable,
		postsTable:   postsTable,
		recordsTable: recordsTable,
		dedupTable:   dedupTable,
	}
}

// 投稿内容のバリデーション
func ValidateCreatePostInput(input CreatePostInput) error {
	if strings.TrimSpace(input.BookID) == "" {
		return fmt.Errorf("%w: 本を選択してください", ErrInvalidPost)
	}

	switch input.Status {
	case "reading", "finished", "paused":
		// 有効なステータス
	default:
		return fmt.Errorf("%w: 読書状態が不正です", ErrInvalidPost)
	}

	if utf8.RuneCountInString(input.Comment) > 200 {
		return fmt.Errorf("%w: 投稿内容は200文字以内で入力してください", ErrInvalidPost)
	}

	if input.ExpectedVersion == nil || *input.ExpectedVersion < 0 {
		return fmt.Errorf("%w: 読書状態のバージョンが不正です", ErrInvalidPost)
	}

	return nil
}

// 読書状態と投稿をまとめて保存する
func (s *Service) CreatePost(ctx context.Context, shelfID, userID, requestID string, input CreatePostInput) (*PostItem, *ReadingRecord, error) {
	// JSONから受け取った値を検証
	if err := ValidateCreatePostInput(input); err != nil {
		return nil, nil, err
	}

	// 本棚に参加している本人か確認
	if _, err := s.shelfService.RequireMember(ctx, shelfID, userID); err != nil {
		return nil, nil, err
	}

	// リクエストの重複を防ぐために、リクエストIDと入力データのハッシュを保存する
	payload, err := json.Marshal(input)
	if err != nil {
		return nil, nil, fmt.Errorf("入力データの変換に失敗: %w", err)
	}
	hash := sha256.Sum256(payload)
	hashString := fmt.Sprintf("%x", hash)

	// 同じリクエストが既に処理されていないか確認
	ScopeKey := shelfID + "#" + userID + "#CREATE_POST"

	saved, err := GetRequestDeduplicate(ctx, s.db, s.dedupTable, ScopeKey, requestID)
	if err != nil {
		return nil, nil, err
	}
	if saved != nil {
		// 既に処理済みのリクエストがある場合、入力データのハッシュを比較して同じ内容か確認
		if saved.PayloadHash != hashString {
			return nil, nil, ErrIdempotencyConflict
		}
		return &saved.Response.Post, &saved.Response.ReadingRecord, nil
	}

	// この人・この本の最新状態を取得
	current, err := GetReadingRecord(
		ctx, s.db, s.recordsTable, shelfID, userID, input.BookID,
	)
	if err != nil {
		return nil, nil, err
	}

	// 投稿する本がこの本棚にあるか確認
	found, err := GetShelfBook(ctx, s.db, s.booksTable, shelfID, input.BookID)
	if err != nil {
		return nil, nil, err
	}
	if found == nil {
		return nil, nil, ErrBookNotFound
	}

	// バージョンをDBと比較
	expected := *input.ExpectedVersion // 検証済みなのでnilではない
	if current == nil {
		if expected != 0 {
			return nil, nil, ErrRecordConflict
		}
	} else if current.Version != expected {
		return nil, nil, ErrRecordConflict
	}

	// 投稿履歴を作成
	now := time.Now().UTC()
	timestamp := now.Format(time.RFC3339Nano)
	postID := uuid.New().String()

	post := PostItem{
		ShelfID:         shelfID,
		PostKey:         now.Format("2006-01-02T15:04:05.000000000Z") + "#" + postID,
		PostID:          postID,
		BookID:          input.BookID,
		UserID:          userID,
		Status:          input.Status,
		Comment:         input.Comment,
		ContainsSpoiler: input.ContainsSpoiler,
		CreatedAt:       timestamp,
	}

	// 最新状態を作成
	var finishedAt *string
	if current != nil {
		finishedAt = current.FinishedAt
	}
	if input.Status == "finished" {
		finishedAt = &timestamp
	}

	record := ReadingRecord{
		ShelfID:    shelfID,
		UserBookID: userID + "#" + input.BookID,
		BookID:     input.BookID,
		UserID:     userID,
		Status:     input.Status,
		UpdatedAt:  timestamp,
		FinishedAt: finishedAt,
		Version:    expected + 1,
	}

	dedup := RequestDeduplicationItem{
		ScopeKey:    ScopeKey,
		RequestID:   requestID,
		PayloadHash: hashString,
		Response: SavePostInput{
			Post:          post,
			ReadingRecord: record,
		},
		CreatedAt: timestamp,
	}

	// 3件を1つのトランザクションで保存
	if err := SavePostAndRecord(
		ctx, s.db, s.postsTable, s.recordsTable, s.dedupTable,
		post, record, dedup, expected,
	); err != nil {
		if errors.Is(err, ErrRecordConflict) {
			// 読書状態のバージョンが更新されていた場合は、リクエスト重複チェックの保存に失敗する可能性がある
			saved, err := GetRequestDeduplicate(ctx, s.db, s.dedupTable, ScopeKey, requestID)
			if err != nil {
				return nil, nil, err
			}
			if saved != nil {
				// 既に処理済みのリクエストがある場合、入力データのハッシュを比較して同じ内容か確認
				if saved.PayloadHash != hashString {
					return nil, nil, ErrIdempotencyConflict
				}
				return &saved.Response.Post, &saved.Response.ReadingRecord, nil
			}
		}
		return nil, nil, err
	}

	return &post, &record, nil
}

// 参加中の本棚から最新の読書状態を取得する
func (s *Service) ListReadingForMember(ctx context.Context, shelfID, userID, cursor string, limit int32) ([]ReadingRecord, *string, error) {
	if _, err := s.shelfService.RequireMember(ctx, shelfID, userID); err != nil {
		return nil, nil, err
	}

	return ListReadingRecords(ctx, s.db, s.recordsTable, shelfID, userID, cursor, limit)
}
