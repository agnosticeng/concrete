package query

import (
	"bytes"
	"fmt"

	"github.com/FastFilter/xorfilter"
	"github.com/agnosticeng/concrete/hash"
	"github.com/agnosticeng/concrete/proto"
	"github.com/agnosticeng/concrete/utils"
)

type XorFilterQuery struct {
	idxName string
	values  [][]byte
	hashes  []uint64
}

func XorFilter(idxName string, values [][]byte) *XorFilterQuery {
	return &XorFilterQuery{
		idxName: idxName,
		values:  values,
	}
}

func (this *XorFilterQuery) Init(m map[string]*proto.SkipIndex) error {
	var idx, found = m[this.idxName]

	if !found {
		return &IndexNotFoundError{
			IndexName: this.idxName,
		}
	}

	if idx.Type != proto.SkipIndexType_XOR_FILTER {
		return &IncompatibleIndexTypeError{
			QueryIndexType: proto.SkipIndexType_XOR_FILTER,
			FileIndexType:  idx.Type,
		}
	}

	var (
		hasher hash.Hasher64
		err    error
	)

	hasher, err = hash.NewHasher64(idx.Params.XorFilter.HashFunction)

	if err != nil {
		return err
	}

	for _, v := range this.values {
		this.hashes = append(this.hashes, hasher(v))
	}

	this.values = nil
	return nil
}

func (this *XorFilterQuery) SkipIndexNames() []string {
	return []string{this.idxName}
}

func (this *XorFilterQuery) Match(m map[string]*proto.SkipIndex, data map[string][]byte, i int) (bool, error) {
	var (
		d = m[this.idxName].Data[i].XorFilter
		r = data[this.idxName]
	)

	buf, err := utils.ReadNAt(bytes.NewReader(r), d.Offset, d.Length)

	if err != nil {
		return false, fmt.Errorf("failed to read xor filter data: %w", err)
	}

	var protoFilter proto.XorFilterSkipIndexContent

	if err := protoFilter.UnmarshalVT(buf); err != nil {
		return false, fmt.Errorf("failed to unmarshal xor filter: %w", err)
	}

	var filter xorfilter.BinaryFuse8

	filter.Seed = protoFilter.Seed
	filter.SegmentLength = protoFilter.SegmentLength
	filter.SegmentLengthMask = protoFilter.SegmentLengthMask
	filter.SegmentCount = protoFilter.SegmentCount
	filter.SegmentCountLength = protoFilter.SegmentCountLength
	filter.Fingerprints = protoFilter.Fingerprints

	for _, h := range this.hashes {
		if filter.Contains(h) {
			return true, nil
		}
	}

	return false, nil
}
