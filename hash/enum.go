package hash

import (
	"fmt"
	"strings"

	"github.com/agnosticeng/concrete/proto"
)

func Hash64FunctionFromString(f string) (proto.Hash64Function, error) {
	c, found := proto.Hash64Function_value[strings.ToUpper(f)]

	if !found {
		return proto.Hash64Function_XXHASH, fmt.Errorf("unknown hash64 function: %s", f)
	}

	return proto.Hash64Function(c), nil
}
