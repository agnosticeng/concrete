package builder

import (
	"github.com/agnosticeng/concrete/proto"
)

type MinMaxUInt64Builder struct {
}

func NewMinMaxUInt64Builder() *MinMaxUInt64Builder {
	return &MinMaxUInt64Builder{}
}

func (this *MinMaxUInt64Builder) Type() proto.SkipIndexType {
	return proto.SkipIndexType_MIN_MAX_UINT64
}

func (this *MinMaxUInt64Builder) Params() *proto.SkipIndexParams {
	return &proto.SkipIndexParams{}
}

func (this *MinMaxUInt64Builder) NewRowGroup() RowGroupBuilder {
	return NewMinMaxUInt64RowGroupBuilder()
}

type MinMaxUInt64RowGroupBuilder struct {
	initialized bool
	min         uint64
	max         uint64
}

func NewMinMaxUInt64RowGroupBuilder() *MinMaxUInt64RowGroupBuilder {
	return &MinMaxUInt64RowGroupBuilder{}
}

type MinMaxUInt64Values uint64

func (this *MinMaxUInt64RowGroupBuilder) Index(values Values) error {
	var v = uint64(values.MinMaxUInt64)

	if !this.initialized {
		this.min = v
		this.max = v
		this.initialized = true
	} else {
		this.min = min(this.min, v)
		this.max = max(this.max, v)
	}

	return nil
}

func (this *MinMaxUInt64RowGroupBuilder) Finalize(w CountingWriter) (*proto.SkipIndexData, error) {
	return &proto.SkipIndexData{
		MinMaxUint64: &proto.MinMaxUInt64SkipIndexData{
			Min: this.min,
			Max: this.max,
		},
	}, nil
}
