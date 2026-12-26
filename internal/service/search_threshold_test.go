package service_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/repo"
)

// min_similarity 合法区间是 [0,1]（modelcfg.go 校验），其中 0 与 1 边界也必须真正生效，
// 不能因为 MaxDistance=0 / minSim=0 的哨兵判断被静默回退成默认距离 0.85。
func TestSearchMinSimilarityBoundaryValues(t *testing.T) {
	cases := []struct {
		name     string
		params   string
		wantDist float64
		wantSet  bool
	}{
		{"显式 1（仅完全同向量）", `{"min_similarity":1}`, 0, true},
		{"字符串 1", `{"min_similarity":"1"}`, 0, true},
		{"显式 0（余弦相似度非负）", `{"min_similarity":0}`, 1, true},
		{"常规 0.5", `{"min_similarity":0.5}`, 0.5, true},
		{"越界大于 1 收敛到距离 0", `{"min_similarity":1.5}`, 0, true},
		{"未配置保持零值走默认", `{}`, 0, false},
		{"非法值按未配置处理", `{"min_similarity":"abc"}`, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeSearchStore{hits: []repo.SearchHit{mkHit(1, "a")}}
			resolver := &fakeSearchResolver{embedParams: tc.params}
			_, err := newSearchSvc(store, &fakeSearchEmbedder{}, resolver, nil).Search(context.Background(), 10, "q", 1, 20)
			require.NoError(t, err)
			assert.InDelta(t, tc.wantDist, store.gotTH.MaxDistance, 1e-9)
			assert.Equal(t, tc.wantSet, store.gotTH.MaxDistanceSet)
		})
	}
}
