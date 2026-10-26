package core

import (
	"crypto/md5"
	"encoding/binary"
)

// PseudoFingerprint preserves fingerprint.ml's path/length equality without
// reading contents. The separate Pseudo marker distinguishes it from SHA-256.
func PseudoFingerprint(path string, size int64) Fingerprint {
	var fp Fingerprint
	copy(fp[:3], "LEN")
	binary.LittleEndian.PutUint64(fp[4:12], uint64(size))
	name := md5.Sum([]byte(path))
	copy(fp[12:28], name[:])
	return fp
}
