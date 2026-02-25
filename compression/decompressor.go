package compression

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"

	"github.com/DataDog/zstd"
	"github.com/agnosticeng/concrete/proto"
	"github.com/pierrec/lz4/v4"
)

type Decompressor func([]byte) ([]byte, error)

func NewDecompressor(codec proto.CompressionCodec) (Decompressor, error) {
	switch codec {
	case proto.CompressionCodec_NONE:
		return DecompressNone, nil
	case proto.CompressionCodec_LZ4:
		return DecompressLZ4, nil
	case proto.CompressionCodec_GZIP:
		return DecompressGZIP, nil
	case proto.CompressionCodec_ZSTD:
		return DecompressZSTD(), nil
	default:
		return nil, fmt.Errorf("unknown compression codec: %d", codec)
	}
}

func DecompressNone(data []byte) ([]byte, error) {
	return data, nil
}

func DecompressLZ4(data []byte) ([]byte, error) {
	var r = lz4.NewReader(bytes.NewBuffer(data))
	bytes, err := io.ReadAll(r)

	if err != nil {
		return nil, err
	}

	return bytes, nil
}

func DecompressGZIP(data []byte) ([]byte, error) {
	var r, err = gzip.NewReader(bytes.NewBuffer(data))

	if err != nil {
		return nil, err
	}

	bytes, err := io.ReadAll(r)

	if err != nil {
		return nil, err
	}

	return bytes, nil
}

func DecompressZSTD() Decompressor {
	var ctx = zstd.NewCtx()

	return func(data []byte) ([]byte, error) {
		return ctx.Decompress(nil, data)
	}
}
