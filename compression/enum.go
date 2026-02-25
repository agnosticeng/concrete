package compression

import (
	"fmt"
	"strings"

	"github.com/agnosticeng/concrete/proto"
)

var (
	CompressionCodecNone = "NONE"
	CompressionCodecLZ4  = "LZ4"
	CompressionCodecGZIP = "GZIP"
	CompressionCodecZSTD = "ZSTD"
)

func CompressionCodecFromString(codec string) (proto.CompressionCodec, error) {
	c, found := proto.CompressionCodec_value[strings.ToUpper(codec)]

	if !found {
		return proto.CompressionCodec_NONE, fmt.Errorf("unknown compression codec: %s", codec)
	}

	return proto.CompressionCodec(c), nil
}

func MustCompressionCodecFromString(codec string) proto.CompressionCodec {
	cc, err := CompressionCodecFromString(codec)

	if err != nil {
		panic(err)
	}

	return cc
}
