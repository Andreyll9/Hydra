package appcore

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
)

const (
	ChunkSizeBytes  = 4 * 1024 * 1024 // 4 МБ на чанк
	MaxBigFileBytes = 5 * 1024 * 1024 * 1024
)

type BigFileMeta struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Chunks int    `json:"chunks"`
	KeyB64 string `json:"key"`
}

func (a *AppCore) sendChunkedBigFile(contactID, filePath, replyToID string) error {
	stat, err := os.Stat(filePath)
	if err != nil {
		return fmt.Errorf("файл не найден: %w", err)
	}
	if stat.Size() > MaxBigFileBytes {
		return fmt.Errorf("файл превышает лимит 5 ГБ")
	}

	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}

	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()

	fileID := uuid.New().String()
	totalChunks := int((stat.Size() + ChunkSizeBytes - 1) / ChunkSizeBytes)
	if totalChunks < 1 {
		totalChunks = 1
	}

	client := &http.Client{Timeout: 60 * time.Second}
	buf := make([]byte, ChunkSizeBytes)
	fname := filepath.Base(filePath)

	for i := 0; i < totalChunks; i++ {
		n, readErr := f.Read(buf)
		if readErr != nil && readErr != io.EOF {
			return readErr
		}
		if n == 0 && i > 0 {
			break
		}
		nonce := make([]byte, gcm.NonceSize())
		_, _ = io.ReadFull(rand.Reader, nonce)
		encrypted := gcm.Seal(nonce, nonce, buf[:n], nil)

		u := fmt.Sprintf("https://rtbeta.duckdns.org/chunks/upload?id=%s&idx=%d&size=%d", fileID, i, stat.Size())
		var resp *http.Response
		var upErr error
		for attempt := 0; attempt < 3; attempt++ {
			resp, upErr = client.Post(u, "application/octet-stream", bytes.NewReader(encrypted))
			if upErr == nil && resp != nil && resp.StatusCode == 200 {
				resp.Body.Close()
				break
			}
			if resp != nil {
				resp.Body.Close()
			}
			time.Sleep(500 * time.Millisecond)
		}
		if upErr != nil {
			return fmt.Errorf("ошибка загрузки чанка %d/%d: %w", i+1, totalChunks, upErr)
		}

		pct := int(float64(i+1) / float64(totalChunks) * 100)
		a.Emitter.Emit("chunk_progress", map[string]interface{}{
			"id": fileID, "name": fname, "percent": pct, "mode": "upload",
		})
	}

	meta := BigFileMeta{
		ID:     fileID,
		Name:   fname,
		Size:   stat.Size(),
		Chunks: totalChunks,
		KeyB64: base64.StdEncoding.EncodeToString(key),
	}
	rawMeta, _ := json.Marshal(meta)
	errSend := a.SendText(contactID, "[HYDRA_BIGFILE]:"+string(rawMeta), replyToID)
	if filepath.Base(filepath.Dir(filePath)) == "tmp_uploads" {
		_ = os.Remove(filePath)
	}
	return errSend
}

func (a *AppCore) downloadChunkedBigFile(metaJson string) error {
	var meta BigFileMeta
	if err := json.Unmarshal([]byte(metaJson), &meta); err != nil {
		return fmt.Errorf("некорректные метаданные файла: %w", err)
	}
	key, err := base64.StdEncoding.DecodeString(meta.KeyB64)
	if err != nil {
		return err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}

	tempDir := filepath.Join(a.DataDir, "temp")
	_ = os.MkdirAll(tempDir, 0700)
	outPath := filepath.Join(tempDir, fmt.Sprintf("%d_%s", time.Now().Unix(), filepath.Base(meta.Name)))
	outFile, err := os.Create(outPath)
	if err != nil {
		return err
	}

	client := &http.Client{Timeout: 60 * time.Second}
	for i := 0; i < meta.Chunks; i++ {
		u := fmt.Sprintf("https://rtbeta.duckdns.org/chunks/get?id=%s&idx=%d", meta.ID, i)
		resp, err := client.Get(u)
		if err != nil || resp == nil || resp.StatusCode != 200 {
			outFile.Close()
			_ = os.Remove(outPath)
			return fmt.Errorf("файл удалён с сервера или нет связи (чанк %d)", i+1)
		}
		encData, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || len(encData) < gcm.NonceSize() {
			outFile.Close()
			_ = os.Remove(outPath)
			return fmt.Errorf("повреждён чанк %d", i+1)
		}
		nonce := encData[:gcm.NonceSize()]
		plain, err := gcm.Open(nil, nonce, encData[gcm.NonceSize():], nil)
		if err != nil {
			outFile.Close()
			_ = os.Remove(outPath)
			return fmt.Errorf("ошибка расшифровки E2EE чанка %d", i+1)
		}
		if _, err := outFile.Write(plain); err != nil {
			outFile.Close()
			return err
		}
		pct := int(float64(i+1) / float64(meta.Chunks) * 100)
		a.Emitter.Emit("chunk_progress", map[string]interface{}{
			"id": meta.ID, "name": meta.Name, "percent": pct, "mode": "download",
		})
	}
	outFile.Close()

	a.Emitter.Emit("chunk_downloaded", map[string]interface{}{"path": outPath, "name": meta.Name})
	return nil
}
