package hashutil

import (
	"crypto/md5"
	"encoding/base64"
	"hash/crc64"
	"io"
	"os"
	"strconv"
	"strings"
)

var ecmaTable = crc64.MakeTable(crc64.ECMA)

// CRC64Bytes computes the CRC64-ECMA-182 (Aliyun OSS / XZ variant) checksum
// and returns it as an unsigned base-10 string matching Yostar's launcher.
func CRC64Bytes(data []byte) string {
	sum := crc64.Checksum(data, ecmaTable)
	return strconv.FormatUint(sum, 10)
}

// CRC64File computes the CRC64-ECMA-182 checksum of a file on disk,
// optionally invoking progress(bytesRead, totalSize) periodically.
func CRC64File(path string, progress func(read, total int64)) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	total := info.Size()

	h := crc64.New(ecmaTable)
	buf := make([]byte, 256*1024)
	var readBytes int64
	for {
		n, rerr := f.Read(buf)
		if n > 0 {
			_, _ = h.Write(buf[:n])
			readBytes += int64(n)
			if progress != nil {
				progress(readBytes, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return "", rerr
		}
	}
	return strconv.FormatUint(h.Sum64(), 10), nil
}

// ObjectHash replicates Yostar's @launcher/utils getObjectHash:
// MD5(values.join(";")) encoded as Base64.
func ObjectHash(values ...string) string {
	joined := strings.Join(values, ";")
	sum := md5.Sum([]byte(joined))
	return base64.StdEncoding.EncodeToString(sum[:])
}
