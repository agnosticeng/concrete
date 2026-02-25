package query

import (
	"github.com/agnosticeng/concrete/proto"
	"github.com/hashicorp/go-multierror"
)

type OrQuery struct {
	queries []Query
}

func Or(qs ...Query) *OrQuery {
	return &OrQuery{queries: qs}
}

func (this *OrQuery) Init(m map[string]*proto.SkipIndex) error {
	var res *multierror.Error

	for _, q := range this.queries {
		res = multierror.Append(res, q.Init(m))
	}

	return res.ErrorOrNil()
}

func (this *OrQuery) SkipIndexNames() []string {
	var res []string

	for _, q := range this.queries {
		res = append(res, q.SkipIndexNames()...)
	}

	return res
}

func (this *OrQuery) Match(m map[string]*proto.SkipIndex, data map[string][]byte, i int) (bool, error) {
	for _, q := range this.queries {
		v, err := q.Match(m, data, i)

		if err != nil {
			return false, err
		}

		if v {
			return true, nil
		}
	}

	return false, nil
}
