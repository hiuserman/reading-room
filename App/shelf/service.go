package shelf

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/google/uuid"
	"github.com/hiuserman/user"
)

// ハンドラー側のエラー判定用
var (
	ErrInvalidShelfName   = errors.New("本棚名は1〜60文字で入力してください")
	ErrUnauthorized       = errors.New("ログインが必要です")
	ErrProfileRequired    = errors.New("先にプロフィールを登録してください")
	ErrForbidden          = errors.New("この本棚には参加していません")
	ErrShelfNotFound      = errors.New("本棚が見つかりません")
	ErrShelfOwnerRequired = errors.New("オーナーだけが本棚を削除できます")
	ErrShelfNotEmpty      = errors.New("本棚に本が残っています")
	ErrShelfChanged       = errors.New("本棚の状態が変わりました")
)

// 本棚に関するビジネスロジック
type Service struct {
	db           *dynamodb.Client
	shelvesTable string
	membersTable string
	usersTable   string
}

// Serviceのコンストラクタ
func NewService(db *dynamodb.Client, shelvesTable string, membersTable string, usersTable string) *Service {
	return &Service{
		db:           db,
		shelvesTable: shelvesTable,
		membersTable: membersTable,
		usersTable:   usersTable,
	}
}

// 本棚を作成する
func (s *Service) CreateShelf(ctx context.Context, userID string, name string) (*ShelfDetailResponse, error) {
	if userID == "" {
		return nil, ErrUnauthorized
	}
	// 空白削除
	name = strings.TrimSpace(name)

	if utf8.RuneCountInString(name) < 1 || utf8.RuneCountInString(name) > 60 {
		return nil, ErrInvalidShelfName
	}

	// JWTの本人IDで、登録済みプロフィールを取得する
	profile, err := user.GetUser(ctx, s.db, userID, s.usersTable)
	if err != nil {
		return nil, fmt.Errorf("プロフィールの取得に失敗: %w", err)
	}
	if profile == nil {
		return nil, ErrProfileRequired
	}

	shelf := Shelf{
		ShelfID:   uuid.NewString(),
		Name:      name,
		CreatedBy: userID,
		CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}

	if err := CreateShelfWithOwner(
		ctx,
		s.db,
		s.shelvesTable,
		s.membersTable,
		shelf,
	); err != nil {
		return nil, fmt.Errorf("本棚の作成に失敗: %w", err)
	}

	// 保存に成功したら整形して返す
	response := ShelfDetailResponse{
		ShelfID: shelf.ShelfID,
		Name:    shelf.Name,
		Role:    "owner",
		Members: []MemberResponse{
			{
				UserID:      profile.UserID,
				DisplayName: profile.DisplayName,
			},
		},
	}

	return &response, nil
}

// 本棚への参加状態を確認
// 本の登録・投稿でも使う
func (s *Service) RequireMember(ctx context.Context, shelfID string, userID string) (*Membership, error) {
	_, membership, err := s.getOpenShelfForMember(ctx, shelfID, userID)
	return membership, err
}

// 参加状態と本棚の利用状態を確認する
func (s *Service) getOpenShelfForMember(ctx context.Context, shelfID, userID string) (*Shelf, *Membership, error) {
	if userID == "" {
		return nil, nil, ErrUnauthorized
	}

	membership, err := GetMembership(
		ctx,
		s.db,
		s.membersTable,
		shelfID,
		userID,
	)
	if err != nil {
		return nil, nil, err
	}

	if membership == nil || membership.Status != "active" {
		return nil, nil, ErrForbidden
	}

	shelf, err := GetShelf(ctx, s.db, s.shelvesTable, shelfID)
	if err != nil {
		return nil, nil, err
	}
	if shelf == nil {
		return nil, nil, ErrShelfNotFound
	}
	return shelf, membership, nil
}

// 参加者が本棚情報を取得できる
func (s *Service) GetShelfForMember(ctx context.Context, shelfID string, userID string) (*ShelfDetailResponse, error) {
	shelf, membership, err := s.getOpenShelfForMember(ctx, shelfID, userID)
	if err != nil {
		return nil, err
	}

	memberships, err := ListMemberships(ctx, s.db, s.membersTable, shelfID)
	if err != nil {
		return nil, err
	}

	members := make([]MemberResponse, 0, len(memberships))

	// 有効な参加者だけを表示名とともに返す
	for _, membership := range memberships {
		if membership.Status != "active" {
			continue
		}

		profile, err := user.GetUser(ctx, s.db, membership.UserID, s.usersTable)
		if err != nil {
			return nil, fmt.Errorf("参加者のプロフィールの取得に失敗: %w", err)
		}
		if profile == nil {
			continue
		}

		members = append(members, MemberResponse{
			UserID:      membership.UserID,
			DisplayName: profile.DisplayName,
		})
	}

	return &ShelfDetailResponse{
		ShelfID: shelf.ShelfID,
		Name:    shelf.Name,
		Members: members,
		Role:    membership.Role,
	}, nil
}

// 本人の参加情報から、利用可能な本棚を一覧にする
func (s *Service) ListShelvesForMember(ctx context.Context, userID string, limit int32, afterShelfID string) (*ShelfListResponse, error) {
	if userID == "" {
		return nil, ErrUnauthorized
	}

	shelfIDs, next, err := ListShelfIDsByUser(
		ctx, s.db, s.membersTable, userID, limit, afterShelfID,
	)
	if err != nil {
		return nil, err
	}

	response := &ShelfListResponse{
		Items: make([]ShelfSummary, 0, len(shelfIDs)),
	}
	if next != "" {
		response.NextCursor = &next
	}

	// 参加中で利用可能な本棚を一覧に加える
	for _, shelfID := range shelfIDs {
		shelf, _, err := s.getOpenShelfForMember(ctx, shelfID, userID)
		if errors.Is(err, ErrForbidden) || errors.Is(err, ErrShelfNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}

		response.Items = append(response.Items, ShelfSummary{
			ShelfID: shelf.ShelfID,
			Name:    shelf.Name,
		})
	}

	return response, nil
}

// オーナーが管理する空の本棚に削除日時を付ける
func (s *Service) DeleteShelf(ctx context.Context, shelfID, userID, booksTable string) error {
	shelf, membership, err := s.getOpenShelfForMember(ctx, shelfID, userID)
	if err != nil {
		return err
	}
	if membership.Role != "owner" {
		return ErrShelfOwnerRequired
	}

	// 本棚に本が残っているか確認する
	hasBooks, err := shelfHasBooks(ctx, s.db, booksTable, shelfID)
	if err != nil {
		return err
	}
	if hasBooks {
		return ErrShelfNotEmpty
	}

	return markShelfDeleted(ctx, s.db, s.shelvesTable, s.membersTable, shelf, membership, time.Now().UTC().Format(time.RFC3339Nano))
}
