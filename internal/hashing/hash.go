// Package hashing calculates streaming SHA-256 digests.
package hashing

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
)

// SHA256 reads a stream with constant memory use and checks for cancellation
// between reads. The caller owns (and must close) the reader.
func SHA256(ctx context.Context, reader io.Reader) (string, error) {
	hash := sha256.New()
	buffer := make([]byte, 64*1024)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, err := reader.Read(buffer)
		if n > 0 {
			_, _ = hash.Write(buffer[:n]) // A hash.Hash Write never returns an error.
		}
		if err == io.EOF {
			return hex.EncodeToString(hash.Sum(nil)), nil
		}
		if err != nil {
			return "", err
		}
	}
}
