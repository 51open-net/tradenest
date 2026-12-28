package db

import (
	"reflect"
	"testing"
)

func TestBuildQuery(t *testing.T) {
	type tradeFilter struct {
		ID       F[int64]
		IDs      F[[]int64] `gorm:"column:id"`
		Symbol   F[string]
		Status   F[int]
		Statuses F[[]int] `gorm:"column:status"`
	}
	filter := &tradeFilter{
		ID:       Eq(int64(1)),
		IDs:      In([]int64{1, 2, 3}),
		Symbol:   Like("600519"),
		Status:   NotEq(1),
		Statuses: In([]int{1, 2, 3}),
	}
	query, args, err := BuildQuery(filter)
	if err != nil {
		t.Fatal(err)
	}
	if want := "id = ? AND id IN (?) AND symbol LIKE ? AND status != ? AND status IN (?)"; query != want {
		t.Fatalf("query = %q, want %q", query, want)
	}
	wantArgs := []any{int64(1), []int64{1, 2, 3}, "600519", 1, []int{1, 2, 3}}
	if !reflect.DeepEqual(args, wantArgs) {
		t.Fatalf("args = %#v, want %#v", args, wantArgs)
	}
}
