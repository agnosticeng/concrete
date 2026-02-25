package hash

import (
	"fmt"

	"github.com/agnosticeng/concrete/proto"
	"github.com/cespare/xxhash/v2"
)

type Hasher64 func([]byte) uint64

func NewHasher64(val proto.Hash64Function) (Hasher64, error) {
	switch val {
	case proto.Hash64Function_XXHASH:
		return xxhash.Sum64, nil
	default:
		return nil, fmt.Errorf("unknown hash64 function: %d", val)
	}
}
