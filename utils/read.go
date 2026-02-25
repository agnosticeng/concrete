package utils

import (
	"fmt"
	"io"
)

func ReadNAt(r io.ReaderAt, offset uint64, length uint64) ([]byte, error) {
	var buf = make([]byte, length)

	n, err := r.ReadAt(buf, int64(offset))

	if err != nil {
		return nil, err
	}

	if uint64(n) != length {
		return nil, fmt.Errorf("not enought data read")
	}

	return buf, nil
}
