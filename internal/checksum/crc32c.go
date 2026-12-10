package checksum

import "hash/crc32"

var castagnoli = crc32.MakeTable(crc32.Castagnoli)

// Sum returns the Castagnoli checksum of data.
func Sum(data []byte) uint32 {
	return crc32.Checksum(data, castagnoli)
}

// Frame covers the encoded sequence and length, followed by the payload.
func Frame(sequenceAndLength, payload []byte) uint32 {
	return crc32.Update(Sum(sequenceAndLength), castagnoli, payload)
}
