package api

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryspecx/spm/internal/vault"
)

// testClient 模拟前端完成握手并加解密通信。
type testClient struct {
	t       *testing.T
	base    string
	key     []byte
	session string
}

// newTestClient 完成 RSA 握手。
func newTestClient(t *testing.T, base string) *testClient {
	t.Helper()
	res, err := http.Get(base + "/api/handshake/pubkey")
	if err != nil {
		t.Fatalf("获取公钥失败: %v", err)
	}
	defer res.Body.Close()
	var pubResp struct {
		PublicKey string `json:"public_key"`
	}
	if err := json.NewDecoder(res.Body).Decode(&pubResp); err != nil {
		t.Fatalf("解析公钥失败: %v", err)
	}
	block, _ := pem.Decode([]byte(pubResp.PublicKey))
	if block == nil {
		t.Fatal("公钥 PEM 解析失败")
	}
	pubAny, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	pub, ok := pubAny.(*rsa.PublicKey)
	if !ok {
		t.Fatal("公钥类型异常")
	}

	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	wrapped, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, pub, key, nil)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"key": base64.StdEncoding.EncodeToString(wrapped)})
	hsRes, err := http.Post(base+"/api/handshake", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer hsRes.Body.Close()
	var hs struct {
		SessionID string `json:"session_id"`
	}
	if err := json.NewDecoder(hsRes.Body).Decode(&hs); err != nil || hs.SessionID == "" {
		t.Fatalf("握手失败: %v", err)
	}
	return &testClient{t: t, base: base, key: key, session: hs.SessionID}
}

// call 发送加密请求并解密响应。
func (c *testClient) call(path string, payload any) testResponse {
	c.t.Helper()
	plain, err := json.Marshal(payload)
	if err != nil {
		c.t.Fatal(err)
	}
	block, err := aes.NewCipher(c.key)
	if err != nil {
		c.t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		c.t.Fatal(err)
	}
	nonce := make([]byte, 12)
	if _, err := rand.Read(nonce); err != nil {
		c.t.Fatal(err)
	}
	sealed := gcm.Seal(nil, nonce, plain, nil)
	reqBody, _ := json.Marshal(Envelope{
		Nonce: base64.StdEncoding.EncodeToString(nonce),
		Data:  base64.StdEncoding.EncodeToString(sealed),
	})
	req, err := http.NewRequest(http.MethodPost, c.base+path, bytes.NewReader(reqBody))
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(sessionHeader, c.session)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	var env Envelope
	if err := json.NewDecoder(res.Body).Decode(&env); err != nil {
		c.t.Fatalf("响应不是加密报文: %v", err)
	}
	nonceBytes, err := base64.StdEncoding.DecodeString(env.Nonce)
	if err != nil {
		c.t.Fatal(err)
	}
	data, err := base64.StdEncoding.DecodeString(env.Data)
	if err != nil {
		c.t.Fatal(err)
	}
	response, err := gcm.Open(nil, nonceBytes, data, nil)
	if err != nil {
		c.t.Fatalf("响应解密失败: %v", err)
	}
	var out testResponse
	if err := json.Unmarshal(response, &out); err != nil {
		c.t.Fatalf("响应解析失败: %v (%s)", err, response)
	}
	return out
}

type testResponse struct {
	OK    bool            `json:"ok"`
	Data  json.RawMessage `json:"data"`
	Error string          `json:"error"`
	Code  string          `json:"code"`
}

// TestAPIFlow 验证握手、初始化、条目读写与锁定流程。
func TestAPIFlow(t *testing.T) {
	dir := t.TempDir()
	service := vault.NewService(filepath.Join(dir, "vault.spm"), log.New(io.Discard, "", 0))
	server, err := NewServer(service, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatalf("创建服务失败: %v", err)
	}
	httpServer := httptest.NewServer(server.Handler())
	defer httpServer.Close()
	client := newTestClient(t, httpServer.URL)

	status := client.call("/api/status", map[string]any{})
	if !status.OK || !bytes.Contains(status.Data, []byte(`"initialized":false`)) {
		t.Fatalf("初始状态异常: %+v %s", status, status.Data)
	}

	initResp := client.call("/api/vault/init", map[string]string{"passphrase": "secret123"})
	if !initResp.OK {
		t.Fatalf("初始化失败: %+v", initResp)
	}
	var snapshot vault.Snapshot
	if err := json.Unmarshal(initResp.Data, &snapshot); err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Categories) != 6 {
		t.Fatalf("分类数量异常: %v", snapshot.Categories)
	}

	createResp := client.call("/api/entries/create", vault.EntryInput{
		Title: "GitHub", Category: "网站", Account: "robin", Password: "s3cret!",
	})
	if !createResp.OK {
		t.Fatalf("新增条目失败: %+v", createResp)
	}
	var created struct {
		Entry    vault.EntryView `json:"entry"`
		Snapshot vault.Snapshot  `json:"snapshot"`
	}
	if err := json.Unmarshal(createResp.Data, &created); err != nil {
		t.Fatal(err)
	}

	reveal := client.call("/api/entries/reveal", map[string]string{"id": created.Entry.ID, "field": "password"})
	if !reveal.OK || !bytes.Contains(reveal.Data, []byte("s3cret!")) {
		t.Fatalf("密码查看失败: %+v %s", reveal, reveal.Data)
	}

	lockResp := client.call("/api/vault/lock", map[string]any{})
	if !lockResp.OK {
		t.Fatalf("锁定失败: %+v", lockResp)
	}
	if reveal := client.call("/api/entries/reveal", map[string]string{"id": created.Entry.ID, "field": "password"}); reveal.Code != vault.CodeLocked {
		t.Fatalf("锁定后应拒绝访问: %+v", reveal)
	}

	wrong := client.call("/api/vault/unlock", map[string]string{"passphrase": "wrong-password"})
	if wrong.OK || wrong.Code != vault.CodeInvalidPassphrase {
		t.Fatalf("错误口令应解锁失败: %+v", wrong)
	}
	if status := client.call("/api/status", map[string]any{}); !bytes.Contains(status.Data, []byte(`"unlocked":false`)) {
		t.Fatalf("解锁失败后仓库应保持锁定: %s", status.Data)
	}

	unlock := client.call("/api/vault/unlock", map[string]string{"passphrase": "secret123"})
	if !unlock.OK {
		t.Fatalf("解锁失败: %+v", unlock)
	}
	snapshotResp := client.call("/api/vault/snapshot", map[string]any{})
	if !snapshotResp.OK {
		t.Fatalf("获取仓库失败: %+v", snapshotResp)
	}
	var snap vault.Snapshot
	if err := json.Unmarshal(snapshotResp.Data, &snap); err != nil {
		t.Fatal(err)
	}
	if len(snap.Entries) != 1 || snap.Entries[0].Title != "GitHub" {
		t.Fatalf("条目数据异常: %+v", snap.Entries)
	}
	if bytes.Contains(snapshotResp.Data, []byte("s3cret!")) {
		t.Fatal("仓库视图不应包含密码明文")
	}

	backupResp := client.call("/api/vault/backup", map[string]any{})
	if !backupResp.OK {
		t.Fatalf("备份失败: %+v", backupResp)
	}
	var backup vault.BackupInfo
	if err := json.Unmarshal(backupResp.Data, &backup); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(backup.Filename, "vault.spm.") || len(backup.Filename) != len("vault.spm.")+8 {
		t.Fatalf("备份文件名异常: %s", backup.Filename)
	}
	raw, err := os.ReadFile(filepath.Join(dir, backup.Filename))
	if err != nil {
		t.Fatalf("读取备份文件失败: %v", err)
	}
	if backup.Size != len(raw) || backup.Hash != fmt.Sprintf("%x", sha256.Sum256(raw)) {
		t.Fatalf("备份校验值异常: %+v", backup)
	}
	checksums, err := os.ReadFile(filepath.Join(dir, "vault.spm.sha256"))
	if err != nil || !bytes.Contains(checksums, []byte(backup.Hash+"  "+backup.Filename)) {
		t.Fatalf("哈希清单异常: %v %s", err, checksums)
	}
}
