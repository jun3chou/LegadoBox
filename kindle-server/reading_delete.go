package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// handleDeleteReadingBook removes a single book's reading record from local
// reading-time-v2, the CRDT reading ledger, and external import stores while
// preserving all daily, yearly, and total reading durations.
func (a *App) handleDeleteReadingBook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		BookID string `json:"bookId"`
		Name   string `json:"name"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效请求")
		return
	}
	bookID := strings.TrimSpace(req.BookID)
	if bookID == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少书籍 ID")
		return
	}

	a.readingMu.Lock()
	defer a.readingMu.Unlock()

	if isLegadoRunningFn() {
		writeJSONError(w, http.StatusConflict, "检测到开源阅读正在运行，请先退出开源阅读后再删除阅读记录，避免数据被覆盖")
		return
	}

	now := time.Now()
	ledger, _, err := a.ingestLocalReadingTimeLocked(now)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("读取当前阅读记录失败: %v", err))
		return
	}

	idToCanon, _, idToName := buildShelfBookKeyMaps(a.root)
	localDoc, hasLocal := readDiskReadingV2(a.root, now)
	peerDoc, hasPeers := readPeerReadingV2(a.root)
	store := loadExternalReadingStore(a.root)

	targetCanon := idToCanon[bookID]
	targetName := strings.TrimSpace(req.Name)
	if targetName == "" {
		if hasLocal && localDoc.Books[bookID] != nil {
			targetName = strings.TrimSpace(localDoc.Books[bookID].Name)
		}
		if targetName == "" {
			targetName = strings.TrimSpace(idToName[bookID])
		}
		if targetName == "" {
			for _, dev := range ledger.Devices {
				if dev == nil {
					continue
				}
				for canon, bk := range dev.Books {
					if bk == nil {
						continue
					}
					if bookIDForContrib(canon, bk) == bookID || bk.LastBookID == bookID || (targetCanon != "" && canon == targetCanon) || canon == "id:"+bookID {
						if nm := strings.TrimSpace(bk.Name); nm != "" {
							targetName = nm
							break
						}
					}
				}
				if targetName != "" {
					break
				}
			}
		}
		if targetName == "" && hasPeers && peerDoc.Books[bookID] != nil {
			targetName = strings.TrimSpace(peerDoc.Books[bookID].Name)
		}
	}
	matchByName := targetName != "" && targetName != bookID

	matches := func(id, canonKey, name string) bool {
		if id != "" && id == bookID {
			return true
		}
		if targetCanon != "" && canonKey != "" && canonKey == targetCanon {
			return true
		}
		if canonKey == "id:"+bookID {
			return true
		}
		if matchByName && strings.TrimSpace(name) == targetName {
			return true
		}
		return false
	}

	var localKeys []string
	if hasLocal {
		for id, bk := range localDoc.Books {
			if bk == nil {
				continue
			}
			if matches(id, idToCanon[id], bk.Name) {
				localKeys = append(localKeys, id)
			}
		}
	}

	ledgerMatched := false
	for _, dev := range ledger.Devices {
		if dev == nil {
			continue
		}
		for canon, bk := range dev.Books {
			if bk == nil {
				continue
			}
			if matches(bookIDForContrib(canon, bk), canon, bk.Name) || (bk.LastBookID != "" && bk.LastBookID == bookID) {
				ledgerMatched = true
				break
			}
		}
		if ledgerMatched {
			break
		}
	}

	extBookMatches := func(bk ExternalReadingBook) bool {
		shelfID := ""
		if strings.HasPrefix(bk.Target, "shelf:") {
			shelfID = strings.TrimPrefix(bk.Target, "shelf:")
		}
		return matches(bk.SourceBookID, bk.CanonKey, bk.Title) || (shelfID != "" && matches(shelfID, idToCanon[shelfID], bk.Title))
	}

	storeMatched := false
	for _, src := range store.Sources {
		if src == nil {
			continue
		}
		for _, bk := range src.Books {
			if extBookMatches(bk) {
				storeMatched = true
				break
			}
		}
		if storeMatched {
			break
		}
	}

	peerResidual := false
	if hasPeers {
		for id, bk := range peerDoc.Books {
			if bk == nil {
				continue
			}
			if matches(id, idToCanon[id], bk.Name) {
				peerResidual = true
				break
			}
		}
	}

	if len(localKeys) == 0 && !ledgerMatched && !storeMatched {
		if peerResidual {
			writeJSONError(w, http.StatusConflict, "该书记录来自其他设备的 WebDAV 同步，请到原阅读设备删除")
			return
		}
		writeJSONError(w, http.StatusNotFound, "未找到对应的阅读记录")
		return
	}

	displayName := targetName
	if displayName == "" {
		displayName = bookID
	}
	beforeStats := ReadLegadoReadingStats(a.root, now)
	summary := fmt.Sprintf("删除「%s」阅读记录前备份（保留总计 %s）", displayName, formatReadingImportActionDur(beforeStats.TotalSec))
	snapMeta, err := a.createReadingImportSnapshotLocked("delete-book", "", displayName, summary, now)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	removedCount := 0
	localChanged := false
	for _, id := range localKeys {
		delete(localDoc.Books, id)
		localChanged = true
		removedCount++
	}

	ledgerChanged := false
	for _, dev := range ledger.Devices {
		if dev == nil {
			continue
		}
		for canon, bk := range dev.Books {
			if bk == nil {
				continue
			}
			if matches(bookIDForContrib(canon, bk), canon, bk.Name) || (bk.LastBookID != "" && bk.LastBookID == bookID) {
				delete(dev.Books, canon)
				ledgerChanged = true
				if len(localKeys) == 0 {
					removedCount++
				}
			}
		}
	}

	storeChanged := false
	for _, src := range store.Sources {
		if src == nil || len(src.Books) == 0 {
			continue
		}
		kept := make([]ExternalReadingBook, 0, len(src.Books))
		for _, bk := range src.Books {
			if extBookMatches(bk) {
				storeChanged = true
				if len(localKeys) == 0 {
					removedCount++
				}
				continue
			}
			kept = append(kept, bk)
		}
		if len(kept) != len(src.Books) {
			src.Books = kept
		}
	}

	nativeSync := hasLegadoNativeReadingStatsSync(a.root)
	var docToWrite *RawReadingV2
	if nativeSync {
		if hasLocal && localChanged {
			docToWrite = &localDoc
		}
	} else {
		if hasLocal && len(ledger.Devices) <= 1 {
			if localChanged {
				docToWrite = &localDoc
			}
		} else if len(ledger.Devices) > 1 {
			mergedDoc := a.buildMergedReadingV2(ledger)
			if hasLocal && mergedDoc.TotalSec < localDoc.TotalSec {
				mergedDoc.TotalSec = localDoc.TotalSec
			}
			docToWrite = &mergedDoc
		}
	}

	if docToWrite != nil {
		payload := FormatReadingTimeV2(*docToWrite)
		if _, ok := ParseReadingTimeV2Full(payload); !ok || validateKindleLegadoReadingTimeV2(payload, a.shelfIDSet()) != nil {
			writeJSONError(w, http.StatusInternalServerError, "生成 reading-time-v2 校验失败，已中止写入以保护原有数据")
			return
		}
	}

	if storeChanged {
		if err := saveExternalReadingStore(a.root, store); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	if localChanged || ledgerChanged || storeChanged {
		ledger.Revision++
	}
	if docToWrite != nil {
		if err := a.writeMergedReadingTimeV2Locked(*docToWrite, &ledger); err != nil {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("写入 reading-time-v2 失败: %v", err))
			return
		}
	} else {
		if err := saveReadingLedger(a.root, ledger); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	a.invalidateStatusCache()
	a.notifyReceiptWatch()

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"bookId":       bookID,
		"name":         displayName,
		"removedCount": removedCount,
		"peerResidual": peerResidual,
		"backup":       snapMeta,
	})
}
