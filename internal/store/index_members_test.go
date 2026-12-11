package store

import (
	"context"
	"testing"
)

func TestIndexMembersReplaceAndFailure(t *testing.T) {
	st := openBoardsStore(t)
	ctx := context.Background()
	set, meta, err := st.IndexMembers(ctx, "000300")
	if err != nil || len(set) != 0 || meta.UpdatedAt != 0 {
		t.Fatalf("空名单：%v %+v %v", set, meta, err)
	}
	if err := st.ReplaceIndexMembers(ctx, "000300", "csindex", []string{"600519", "000001", "600519"}, 1000); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordIndexMemberFailure(ctx, "000300", "中证官网：超时", 2000); err != nil {
		t.Fatal(err)
	}
	set, meta, err = st.IndexMembers(ctx, "000300")
	if err != nil {
		t.Fatal(err)
	}
	if len(set) != 2 || !set["600519"] || meta.Source != "csindex" || meta.Count != 3 || meta.UpdatedAt != 1000 || meta.LastTry != 2000 || meta.LastError != "中证官网：超时" {
		t.Fatalf("失败后应保留旧名单并记原因：%v %+v", set, meta)
	}
	if err := st.ReplaceIndexMembers(ctx, "000300", "eastmoney", []string{"601398"}, 3000); err != nil {
		t.Fatal(err)
	}
	set, meta, _ = st.IndexMembers(ctx, "000300")
	if len(set) != 1 || !set["601398"] || meta.LastError != "" || meta.Source != "eastmoney" {
		t.Fatalf("整体替换：%v %+v", set, meta)
	}
	if err := st.ReplaceIndexMembers(ctx, "000300", "csindex", nil, 4000); err == nil {
		t.Fatal("空名单不应入库")
	}
}
