package alg

import "golang.org/x/crypto/argon2"

// deriveArgon2id 封装 Argon2id 调用，便于集中维护参数语义。
func deriveArgon2id(password, salt []byte, memory, iterations uint32, threads uint8) []byte {
	return argon2.IDKey(password, salt, iterations, memory, threads, KeyLen)
}
