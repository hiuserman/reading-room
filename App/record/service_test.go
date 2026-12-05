package record

import (
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

func TestValidateCreatePostInput(t *testing.T) {
	version := int64(0)
	valid := CreatePostInput{BookID: "book-1", Status: "finished", ExpectedVersion: &version}
	if err := ValidateCreatePostInput(valid); err != nil {
		t.Fatalf("空のひとことを含む有効な投稿が拒否されました: %v", err)
	}

	invalid := valid
	invalid.Status = "unknown"
	if err := ValidateCreatePostInput(invalid); !errors.Is(err, ErrInvalidPost) {
		t.Fatalf("無効な状態のエラー = %v, want ErrInvalidPost", err)
	}
}

func TestRecordWriteConflict(t *testing.T) {
	conflict := &types.TransactionCanceledException{
		CancellationReasons: []types.CancellationReason{
			{Code: aws.String("None")},
			{Code: aws.String("ConditionalCheckFailed")},
		},
	}
	if !isRecordWriteConflict(conflict) {
		t.Fatal("条件付き書き込みの競合を検出できませんでした")
	}

	other := &types.TransactionCanceledException{
		CancellationReasons: []types.CancellationReason{{Code: aws.String("ValidationError")}},
	}
	if isRecordWriteConflict(other) {
		t.Fatal("検証エラーを競合と誤判定しました")
	}
}
