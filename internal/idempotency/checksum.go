package idempotency

import "crypto/sha256"

func Checksum(b []byte) []byte {
	sum := sha256.Sum256(b)
	return sum[:]
}
