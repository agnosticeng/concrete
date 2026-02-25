package query

import (
	"github.com/agnosticeng/concrete/proto"
)

type NotQuery struct {
	inner Query
}

func Not(q Query) *NotQuery {
	return &NotQuery{inner: q}
}

func (this *NotQuery) Init(m map[string]*proto.SkipIndex) error {
	return this.inner.Init(m)
}

func (this *NotQuery) SkipIndexNames() []string {
	return this.inner.SkipIndexNames()
}

func (this *NotQuery) Match(m map[string]*proto.SkipIndex, data map[string][]byte, i int) (bool, error) {
	v, err := this.inner.Match(m, data, i)

	if err != nil {
		return false, err
	}

	return !v, nil
}
