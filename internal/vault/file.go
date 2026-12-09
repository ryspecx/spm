package vault

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/ryspecx/spm/internal/alg"
)

// 文件头常量。
const (
	fileMagic     = "SPMVAULT"
	FileVersion   = uint16(0x0200) // 对应仓库数据版本 2.0
	headerSize    = 71
	maxCipherSize = 256 << 20 // 256 MiB，防止异常长度导致内存问题
	keyBlobSize   = alg.NonceLen + alg.KeyLen + alg.TagLen
)

// Header 是密码仓库文件头。
type Header struct {
	Memory     uint32
	Iterations uint32
	Threads    uint8
	Salt       []byte
	CipherSHA  []byte
	CipherLen  uint32
}

// Container 是解析后的仓库文件。
type Container struct {
	Header    Header
	VaultKey  []byte // 仓库密钥密文
	VaultData []byte // 仓库数据密文
}

// AAD 返回用于 AES-GCM 的附加认证数据。
// 文件头中的 SHA256 字段在计算时填零，其余字段全部参与认证。
func (h Header) AAD() []byte {
	return BuildAAD(h.Memory, h.Iterations, h.Threads, h.Salt, h.CipherLen)
}

// BuildAAD 按文件头布局构造 AAD（SHA256 字段置零）。
func BuildAAD(memory, iterations uint32, threads uint8, salt []byte, cipherLen uint32) []byte {
	buf := make([]byte, 0, headerSize)
	buf = append(buf, fileMagic...)
	buf = binary.BigEndian.AppendUint16(buf, FileVersion)
	buf = binary.BigEndian.AppendUint32(buf, memory)
	buf = binary.BigEndian.AppendUint32(buf, iterations)
	buf = append(buf, threads)
	buf = append(buf, salt...)
	buf = append(buf, make([]byte, 32)...)
	buf = binary.BigEndian.AppendUint32(buf, cipherLen)
	return buf
}

// Marshal 将仓库文件序列化为 SPMVAULT v2.0 二进制格式。
func (c *Container) Marshal() ([]byte, error) {
	if len(c.VaultKey) != keyBlobSize {
		return nil, fmt.Errorf("仓库密钥密文长度异常: %d", len(c.VaultKey))
	}
	if len(c.VaultData) < alg.NonceLen+alg.TagLen {
		return nil, errors.New("仓库数据密文长度异常")
	}
	if len(c.Header.Salt) != alg.SaltLen {
		return nil, errors.New("盐值长度异常")
	}
	cipherLen := len(c.VaultKey) + len(c.VaultData)
	if cipherLen > maxCipherSize {
		return nil, errors.New("密文过大")
	}
	cipherBytes := make([]byte, 0, cipherLen)
	cipherBytes = append(cipherBytes, c.VaultKey...)
	cipherBytes = append(cipherBytes, c.VaultData...)
	sum := alg.SHA256Sum(cipherBytes)

	buf := make([]byte, 0, headerSize+cipherLen)
	buf = append(buf, fileMagic...)
	buf = binary.BigEndian.AppendUint16(buf, FileVersion)
	buf = binary.BigEndian.AppendUint32(buf, c.Header.Memory)
	buf = binary.BigEndian.AppendUint32(buf, c.Header.Iterations)
	buf = append(buf, c.Header.Threads)
	buf = append(buf, c.Header.Salt...)
	buf = append(buf, sum...)
	buf = binary.BigEndian.AppendUint32(buf, uint32(cipherLen))
	buf = append(buf, cipherBytes...)
	return buf, nil
}

// ParseContainer 解析并校验仓库文件，包括魔数、版本、长度与 SHA256 完整性。
func ParseContainer(raw []byte) (*Container, error) {
	if len(raw) < headerSize {
		return nil, fmt.Errorf("%w: 文件长度不足", ErrTampered)
	}
	if string(raw[:8]) != fileMagic {
		return nil, fmt.Errorf("%w: 文件魔数错误", ErrTampered)
	}
	version := binary.BigEndian.Uint16(raw[8:10])
	if version != FileVersion {
		return nil, fmt.Errorf("%w: 不支持的文件版本 0x%04X", ErrTampered, version)
	}
	memory := binary.BigEndian.Uint32(raw[10:14])
	iterations := binary.BigEndian.Uint32(raw[14:18])
	threads := raw[18]
	salt := append([]byte(nil), raw[19:35]...)
	sum := append([]byte(nil), raw[35:67]...)
	cipherLen := binary.BigEndian.Uint32(raw[67:71])

	if memory == 0 || memory > 1<<20 || iterations == 0 || iterations > 64 || threads == 0 || threads > 64 {
		return nil, fmt.Errorf("%w: Argon2id 参数非法", ErrTampered)
	}
	if cipherLen > maxCipherSize {
		return nil, fmt.Errorf("%w: 密文长度非法", ErrTampered)
	}
	if len(raw) != headerSize+int(cipherLen) {
		return nil, fmt.Errorf("%w: 密文长度与文件不符", ErrTampered)
	}
	cipherBytes := raw[headerSize:]
	if !bytes.Equal(alg.SHA256Sum(cipherBytes), sum) {
		return nil, fmt.Errorf("%w: 密文校验失败", ErrTampered)
	}
	if len(cipherBytes) < keyBlobSize+alg.NonceLen+alg.TagLen {
		return nil, fmt.Errorf("%w: 密文结构非法", ErrTampered)
	}

	return &Container{
		Header: Header{
			Memory:     memory,
			Iterations: iterations,
			Threads:    threads,
			Salt:       salt,
			CipherSHA:  sum,
			CipherLen:  cipherLen,
		},
		VaultKey:  cipherBytes[:keyBlobSize],
		VaultData: cipherBytes[keyBlobSize:],
	}, nil
}
