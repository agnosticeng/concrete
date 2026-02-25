package query

import (
	"github.com/agnosticeng/concrete/proto"
)

type MatchAllQuery struct{}

func MatchAll() *MatchAllQuery {
	return &MatchAllQuery{}
}

func (this *MatchAllQuery) Init(m map[string]*proto.SkipIndex) error {
	return nil
}

func (this *MatchAllQuery) SkipIndexNames() []string {
	return nil
}

func (this *MatchAllQuery) Match(m map[string]*proto.SkipIndex, im map[string][]byte, i int) (bool, error) {
	return true, nil
}
