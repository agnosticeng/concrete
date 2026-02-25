package query

import (
	"math"

	"github.com/agnosticeng/concrete/proto"
	"github.com/samber/mo"
)

type MinMaxUInt64Query struct {
	idxName string
	min     mo.Option[uint64]
	max     mo.Option[uint64]
}

func MinMaxUInt64(idxName string, min mo.Option[uint64], max mo.Option[uint64]) *MinMaxUInt64Query {
	return &MinMaxUInt64Query{
		idxName: idxName,
		min:     min,
		max:     max,
	}
}

func (this *MinMaxUInt64Query) Init(m map[string]*proto.SkipIndex) error {
	var idx, found = m[this.idxName]

	if !found {
		return &IndexNotFoundError{
			IndexName: this.idxName,
		}
	}

	if idx.Type != proto.SkipIndexType_MIN_MAX_UINT64 {
		return &IncompatibleIndexTypeError{
			QueryIndexType: proto.SkipIndexType_MIN_MAX_UINT64,
			FileIndexType:  idx.Type,
		}
	}

	return nil
}

func (this *MinMaxUInt64Query) SkipIndexNames() []string {
	return []string{this.idxName}
}

func (this *MinMaxUInt64Query) Match(m map[string]*proto.SkipIndex, im map[string][]byte, i int) (bool, error) {
	var data = m[this.idxName].Data[i].MinMaxUint64

	if this.min.OrElse(0) > data.Max {
		return false, nil
	}

	if this.max.OrElse(math.MaxUint64) < data.Min {
		return false, nil
	}

	return true, nil
}
