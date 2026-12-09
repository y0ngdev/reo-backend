package utils

import "strings"
import "github.com/segmentio/ksuid"

func NewID(prefix string) string {
	id := ksuid.New()
	prefix = strings.ToLower(prefix)

	return prefix + id.String()
}
