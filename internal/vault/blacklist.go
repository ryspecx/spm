package vault

import (
	_ "embed"
	"strings"
)

//go:embed blacklist.txt
var blacklistData string

// commonPasswords 是从 zxcvbn 常见泄露口令字典中截取的高频弱口令集合（已归一化为小写）。
var commonPasswords = buildBlacklist(blacklistData)

func buildBlacklist(data string) map[string]struct{} {
	m := make(map[string]struct{}, 20000)
	for _, line := range strings.Split(data, "\n") {
		line = strings.ToLower(strings.TrimSpace(line))
		if line != "" {
			m[line] = struct{}{}
		}
	}
	return m
}

func isCommonPassword(password string) bool {
	_, ok := commonPasswords[strings.ToLower(strings.TrimSpace(password))]
	return ok
}
