package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const phoneStatsPath = "LegadoPlus/Sync/statistics.json"
const phoneStatsLimit = 8 << 20

var nutstoreVersion = regexp.MustCompile("^[a-zA-Z0-9._~+/=-]{22}$")

// Nutstore compares the opaque value verbatim. Quoting its bare token causes
// a precondition failure even when the representation has not changed.
func readerMatchTag(tag string, nutstore bool) bool {
	if len(tag) >= 3 && tag[0] == '"' && tag[len(tag)-1] == '"' && !strings.ContainsAny(tag[1:len(tag)-1], "\"\r\n") {
		return true
	}
	return nutstore && !strings.HasPrefix(tag, "W/") && nutstoreVersion.MatchString(tag)
}

// Use only the cumulative mobile receipts. Native local and peer totals are
// not attributable to individual phones and must never be re-exported here.
func (a *App) backfillPhoneHistory(ctx context.Context, ext *SavedWebDavSnapshot) error {
	if ext == nil || !ReadLegadoWebDavSyncContent(a.root).Library {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(a.root, "legado-box", "reader-peer-ledger.json"))
	if os.IsNotExist(err) {
		return nil
	}
	var ledger readerTimeLedger
	if err != nil || json.Unmarshal(raw, &ledger) != nil || ledger == nil {
		return errors.New("手机阅读时长账本读取失败")
	}
	batch := make(map[string]legadoWebDavReadingDevice)
	for cid := range ledger {
		if doc, ok := buildPhoneReadingV2FromLedger(a.root, cid, ledger, ShelfBook{}); ok {
			batch[phoneReadingStatsDeviceID(cid)] = phoneReadingStatsFromDoc(doc)
		}
	}
	if len(batch) == 0 {
		return nil
	}
	return uploadPhoneHistory(ctx, ext, batch)
}

type statsDAV struct {
	client   *http.Client
	cfg      *SavedWebDavSnapshot
	nutstore bool
}

func uploadPhoneHistory(ctx context.Context, ext *SavedWebDavSnapshot, batch map[string]legadoWebDavReadingDevice) error {
	base, err := url.Parse(strings.TrimRight(ext.URL, "/"))
	if err != nil || base.Hostname() == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" || (base.Scheme != "https" && !(base.Scheme == "http" && ext.AllowHttp)) {
		return errors.New("WebDAV 地址不支持同步")
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	client := newOutboundHTTPClient(12*time.Second, 8*time.Second, func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse })
	defer client.CloseIdleConnections()
	d := statsDAV{client, ext, base.Scheme == "https" && strings.EqualFold(base.Hostname(), "dav.jianguoyun.com")}
	return d.update(ctx, batch)
}

func (d statsDAV) request(ctx context.Context, method, path string, body []byte, headers map[string]string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(d.cfg.URL, "/")+"/"+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if d.cfg.Username != "" || d.cfg.Password != "" {
		req.SetBasicAuth(d.cfg.Username, d.cfg.Password)
	}
	req.Header.Set("Cache-Control", "no-cache")
	if body != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	for key, val := range headers {
		req.Header.Set(key, val)
	}
	return d.client.Do(req)
}

func (d statsDAV) write(ctx context.Context, method, path string, body []byte, headers map[string]string) (int, error) {
	r, err := d.request(ctx, method, path, body, headers)
	if err != nil {
		return 0, err
	}
	r.Body.Close()
	return r.StatusCode, nil
}

// If-None-Match:* does not prevent a second creator on Nutstore. Only the
// random temporary object can be overwritten; MOVE refuses an existing target.
func (d statsDAV) create(ctx context.Context, body []byte) (int, error) {
	for _, dir := range []string{"LegadoPlus", "LegadoPlus/Sync"} {
		if _, err := d.write(ctx, "MKCOL", dir, nil, nil); err != nil {
			return 0, err
		}
	}
	if !d.nutstore {
		return d.write(ctx, "PUT", phoneStatsPath, body, map[string]string{"If-None-Match": "*"})
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return 0, err
	}
	tmp := phoneStatsPath + "." + hex.EncodeToString(nonce[:]) + ".tmp"
	code, err := d.write(ctx, "PUT", tmp, body, map[string]string{"If-None-Match": "*"})
	if err != nil || code != http.StatusCreated {
		if err == nil {
			err = fmt.Errorf("临时文件写入失败 HTTP %d", code)
		}
		return 0, err
	}
	code, err = d.write(ctx, "MOVE", tmp, nil, map[string]string{"Destination": strings.TrimRight(d.cfg.URL, "/") + "/" + phoneStatsPath, "Overwrite": "F"})
	if err != nil || code != http.StatusCreated {
		d.write(ctx, "DELETE", tmp, nil, nil)
		if err == nil && code != 409 && code != 412 {
			err = fmt.Errorf("创建统计文件失败 HTTP %d", code)
		}
	}
	return code, err
}

func (d statsDAV) update(ctx context.Context, batch map[string]legadoWebDavReadingDevice) error {
	for attempt := 0; attempt < 3; attempt++ {
		r, err := d.request(ctx, "GET", phoneStatsPath, nil, nil)
		if err != nil {
			return err
		}
		data, err := io.ReadAll(io.LimitReader(r.Body, phoneStatsLimit+1))
		r.Body.Close()
		if err != nil {
			return err
		}
		tag := strings.TrimSpace(r.Header.Get("ETag"))
		statusCode := r.StatusCode
		if statusCode == http.StatusConflict && d.nutstore && bytes.Contains(data, []byte("AncestorsNotFound")) {
			statusCode = http.StatusNotFound
		}
		switch statusCode {
		case 200:
			if len(data) > phoneStatsLimit || len(bytes.TrimSpace(data)) == 0 {
				return errors.New("时长文件无效")
			}
		case 404:
			data = nil
		default:
			return fmt.Errorf("读取时长失败 HTTP %d", r.StatusCode)
		}
		changed := false
		for key, document := range batch {
			out, dirty, err := mergePhoneReadingStatsJSON(data, key, document)
			if err != nil {
				return err
			}
			if dirty {
				data = out
				changed = true
			}
		}
		if !changed {
			return nil
		}
		if len(data) > phoneStatsLimit {
			return errors.New("时长文件过大")
		}
		var code int
		if statusCode == 404 {
			code, err = d.create(ctx, data)
		} else {
			if !readerMatchTag(tag, d.nutstore) {
				return errors.New("WebDAV 缺少可用 ETag")
			}
			code, err = d.write(ctx, "PUT", phoneStatsPath, data, map[string]string{"If-Match": tag})
		}
		if err != nil {
			return err
		}
		switch code {
		case 200, 201, 204:
			return nil
		case 409, 412:
			continue
		default:
			return fmt.Errorf("时长写入失败 HTTP %d", code)
		}
	}
	return errors.New("云端阅读时长持续变化")
}
