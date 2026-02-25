package builder

import (
	"io"

	"github.com/agnosticeng/concrete/proto"
)

type CountingWriter interface {
	io.WriteCloser
	Bytes() uint64
}

type Builder interface {
	Type() proto.SkipIndexType
	Params() *proto.SkipIndexParams
	NewRowGroup() RowGroupBuilder
}

type RowGroupBuilder interface {
	Index(Values) error
	Finalize(w CountingWriter) (*proto.SkipIndexData, error)
}

type Values struct {
	MinMaxUInt64 MinMaxUInt64Values
	XorFilter    XorFilterValues
}

type Definition struct {
	Name    string
	Builder Builder
}

func NewDefinition(name string, builder Builder) Definition {
	return Definition{
		Name:    name,
		Builder: builder,
	}
}
