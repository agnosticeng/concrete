package query

import (
	"fmt"

	"github.com/agnosticeng/concrete/proto"
)

type IndexNotFoundError struct {
	IndexName string
}

func (this *IndexNotFoundError) Error() string {
	return fmt.Sprintf("index %s not found", this.IndexName)
}

type IncompatibleIndexTypeError struct {
	QueryIndexType proto.SkipIndexType
	FileIndexType  proto.SkipIndexType
}

func (this *IncompatibleIndexTypeError) Error() string {
	return fmt.Sprintf(
		"query index type is %s but file index type is %s",
		proto.SkipIndexType_name[int32(this.QueryIndexType)],
		proto.SkipIndexType_name[int32(this.FileIndexType)],
	)
}

type Query interface {
	Init(map[string]*proto.SkipIndex) error
	SkipIndexNames() []string
	Match(m map[string]*proto.SkipIndex, data map[string][]byte, i int) (bool, error)
}
