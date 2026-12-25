package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type BookTimeContrib struct {
	Key        string           `json:"key"`
	LastBookID string           `json:"lastBookId,omitempty"`
	Name       string           `json:"name,omitempty"`
	ExtraSec   int64            `json:"extraSec,omitempty"`
	Daily      map[string]int64 `json:"daily,omitempty"`
	Yearly     map[string]int64 `json:"yearly,omitempty"`
}

type DeviceReadingContrib struct {
	DeviceID      string                      `json:"deviceId"`
	DeviceName    string                      `json:"deviceName,omitempty"`
	ModelCode     string                      `json:"modelCode,omitempty"`
	SerialTail    string                      `json:"serialTail,omitempty"`
	UpdatedAtUnix int64                       `json:"updatedAtUnix,omitempty"`
	ExtraTotal    int64                       `json:"extraTotal,omitempty"`
	Daily         map[string]int64            `json:"daily,omitempty"`
	Books         map[string]*BookTimeContrib `json:"books,omitempty"`
}

type ReadingSnapshot struct {
	TotalSec int64                       `json:"totalSec"`
	Daily    map[string]int64            `json:"daily,omitempty"`
	Books    map[string]*BookTimeContrib `json:"books,omitempty"`
}

type ReadingLedger struct {
	Version      int                              `json:"version"`
	Revision     int64                            `json:"revision"`
	PendingFlush bool                             `json:"pendingFlush"`
	Devices      map[string]*DeviceReadingContrib `json:"devices"`
	LastObserved *ReadingSnapshot                 `json:"lastObserved,omitempty"`
}

type DeviceReadingSummary struct {
	DeviceID      string `json:"deviceId"`
	DeviceName    string `json:"deviceName"`
	ModelCode     string `json:"modelCode,omitempty"`
	SerialTail    string `json:"serialTail,omitempty"`
	TodaySec      int64  `json:"todaySec"`
	TotalSec      int64  `json:"totalSec"`
	UpdatedAtUnix int64  `json:"updatedAtUnix,omitempty"`
	IsSelf        bool   `json:"isSelf,omitempty"`
	IsExternal    bool   `json:"isExternal,omitempty"`
}

func readingLedgerPath(root string) string {
	return filepath.Join(root, "legado-box", "reading-ledger.json")
}

func loadReadingLedger(root string) ReadingLedger {
	b, err := os.ReadFile(readingLedgerPath(root))
	if err != nil {
		return ReadingLedger{
			Version: 1,
			Devices: make(map[string]*DeviceReadingContrib),
		}
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return ReadingLedger{
			Version: 1,
			Devices: make(map[string]*DeviceReadingContrib),
		}
	}
	var ledger ReadingLedger
	if err := json.Unmarshal(trimmed, &ledger); err != nil {
		return ReadingLedger{
			Version: 1,
			Devices: make(map[string]*DeviceReadingContrib),
		}
	}
	if ledger.Version <= 0 {
		ledger.Version = 1
	}
	if ledger.Devices == nil {
		ledger.Devices = make(map[string]*DeviceReadingContrib)
	}
	for id, dev := range ledger.Devices {
		if dev == nil {
			delete(ledger.Devices, id)
			continue
		}
		if dev.DeviceID == "" {
			dev.DeviceID = id
		}
		if dev.Daily == nil {
			dev.Daily = make(map[string]int64)
		}
		if dev.Books == nil {
			dev.Books = make(map[string]*BookTimeContrib)
		}
		for bkKey, bk := range dev.Books {
			if bk == nil {
				delete(dev.Books, bkKey)
				continue
			}
			if bk.Key == "" {
				bk.Key = bkKey
			}
			if bk.Daily == nil {
				bk.Daily = make(map[string]int64)
			}
		}
	}
	return ledger
}

func saveReadingLedger(root string, ledger ReadingLedger) error {
	p := readingLedgerPath(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("创建阅读账本目录失败: %w", err)
	}
	data, err := json.MarshalIndent(ledger, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化阅读账本失败: %w", err)
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("写入阅读账本失败: %w", err)
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("保存阅读账本失败: %w", err)
	}
	return nil
}

func migrateSelfReadingLedgerDeviceID(root, oldID, newID, serialTail string) {
	oldID = strings.TrimSpace(oldID)
	newID = strings.TrimSpace(newID)
	serialTail = strings.TrimSpace(serialTail)
	if oldID == "" || newID == "" || oldID == newID || serialTail == "" {
		return
	}
	if _, err := os.Stat(readingLedgerPath(root)); err != nil {
		return
	}
	ledger := loadReadingLedger(root)
	oldDev, ok := ledger.Devices[oldID]
	if !ok || oldDev == nil || ledger.Devices[newID] != nil {
		return
	}
	if !strings.EqualFold(strings.TrimSpace(oldDev.SerialTail), serialTail) {
		return
	}
	oldDev.DeviceID = newID
	ledger.Devices[newID] = oldDev
	delete(ledger.Devices, oldID)
	ledger.Revision++
	if err := saveReadingLedger(root, ledger); err != nil {
		log.Printf("[sync] 迁移本机阅读账本 deviceId (%s -> %s) 失败: %v", oldID, newID, err)
		return
	}
	log.Printf("[sync] 已将本机阅读账本记录从 %s 迁移至 %s (尾号 %s)", oldID, newID, serialTail)
}

func buildShelfBookKeyMaps(root string) (idToCanon map[string]string, canonToID map[string]string, idToName map[string]string) {
	idToCanon = make(map[string]string)
	canonToID = make(map[string]string)
	idToName = make(map[string]string)
	shelf := ReadLegadoShelf(root)
	for _, b := range shelf {
		id := strings.TrimSpace(b.ID)
		if id == "" {
			continue
		}
		if b.Name != "" {
			idToName[id] = b.Name
		}
		var canon string
		if strings.HasPrefix(b.BookURL, "local://") {
			canon = strings.TrimSpace(b.BookURL)
		} else if strings.TrimSpace(b.BookURL) != "" {
			canon = "online:" + strings.TrimSpace(b.Source) + "|" + strings.TrimSpace(b.BookURL)
		} else {
			canon = "id:" + id
		}
		idToCanon[id] = canon
		if _, exists := canonToID[canon]; !exists {
			canonToID[canon] = id
		}
	}
	return idToCanon, canonToID, idToName
}

func readDiskReadingV2(root string, now time.Time) (RawReadingV2, bool) {
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	if b, err := os.ReadFile(filepath.Join(stateDir, "reading-time-v2")); err == nil {
		if doc, ok := ParseReadingTimeV2Full(b); ok {
			return doc, true
		}
	}
	if b, err := os.ReadFile(filepath.Join(stateDir, "reading-time")); err == nil {
		rt := parseReadingTimeBytes(b, now)
		if rt.HasData {
			doc := RawReadingV2{
				Version:  1,
				TotalSec: rt.TotalSec,
				Daily:    make(map[string]int64),
				Years:    make(map[int]int64),
				Books:    make(map[string]*RawReadingV2Book),
			}
			if rt.Date != "" && rt.TodaySec > 0 {
				doc.Daily[rt.Date] = rt.TodaySec
			}
			return doc, true
		}
	}
	return RawReadingV2{
		Version: 1,
		Daily:   make(map[string]int64),
		Years:   make(map[int]int64),
		Books:   make(map[string]*RawReadingV2Book),
	}, false
}

func snapshotFromRawReadingV2(doc RawReadingV2, idToCanon, idToName map[string]string) ReadingSnapshot {
	snap := ReadingSnapshot{
		TotalSec: doc.TotalSec,
		Daily:    make(map[string]int64, len(doc.Daily)),
		Books:    make(map[string]*BookTimeContrib, len(doc.Books)),
	}
	var sumDaily int64
	for d, sec := range doc.Daily {
		if sec > 0 && isEightDigits(d) {
			snap.Daily[d] = sec
			sumDaily += sec
		}
	}
	if snap.TotalSec < sumDaily {
		snap.TotalSec = sumDaily
	}
	for id, bk := range doc.Books {
		if bk == nil || id == "" {
			continue
		}
		canon := idToCanon[id]
		if canon == "" {
			canon = "id:" + id
		}
		name := strings.TrimSpace(bk.Name)
		if name == "" {
			name = idToName[id]
		}
		var sumBk int64
		dailyCopy := make(map[string]int64, len(bk.Daily))
		for d, sec := range bk.Daily {
			if sec > 0 && isEightDigits(d) {
				dailyCopy[d] = sec
				sumBk += sec
			}
		}
		extra := bk.TotalSec - sumBk
		if extra < 0 {
			extra = 0
		}
		if prev, exists := snap.Books[canon]; exists {
			for d, sec := range dailyCopy {
				prev.Daily[d] += sec
			}
			prev.ExtraSec += extra
			if prev.Name == "" {
				prev.Name = name
			}
		} else {
			snap.Books[canon] = &BookTimeContrib{
				Key:        canon,
				LastBookID: id,
				Name:       name,
				ExtraSec:   extra,
				Daily:      dailyCopy,
			}
		}
	}
	return snap
}

func sumDailyMap(m map[string]int64) int64 {
	var total int64
	for _, v := range m {
		if v > 0 {
			total += v
		}
	}
	return total
}

func cloneReadingSnapshot(src *ReadingSnapshot) *ReadingSnapshot {
	if src == nil {
		return nil
	}
	cp := &ReadingSnapshot{
		TotalSec: src.TotalSec,
		Daily:    make(map[string]int64, len(src.Daily)),
		Books:    make(map[string]*BookTimeContrib, len(src.Books)),
	}
	for d, sec := range src.Daily {
		cp.Daily[d] = sec
	}
	for k, bk := range src.Books {
		if bk == nil {
			continue
		}
		bcp := &BookTimeContrib{
			Key:        bk.Key,
			LastBookID: bk.LastBookID,
			Name:       bk.Name,
			ExtraSec:   bk.ExtraSec,
			Daily:      make(map[string]int64, len(bk.Daily)),
		}
		for d, sec := range bk.Daily {
			bcp.Daily[d] = sec
		}
		if len(bk.Yearly) > 0 {
			bcp.Yearly = make(map[string]int64, len(bk.Yearly))
			for yr, sec := range bk.Yearly {
				bcp.Yearly[yr] = sec
			}
		}
		cp.Books[k] = bcp
	}
	return cp
}

func snapshotsEqual(a, b *ReadingSnapshot) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.TotalSec != b.TotalSec || len(a.Daily) != len(b.Daily) || len(a.Books) != len(b.Books) {
		return false
	}
	for d, sec := range a.Daily {
		if b.Daily[d] != sec {
			return false
		}
	}
	for k, bk := range a.Books {
		ob, ok := b.Books[k]
		if !ok || bk.ExtraSec != ob.ExtraSec || len(bk.Daily) != len(ob.Daily) || len(bk.Yearly) != len(ob.Yearly) {
			return false
		}
		for d, sec := range bk.Daily {
			if ob.Daily[d] != sec {
				return false
			}
		}
		for yr, sec := range bk.Yearly {
			if ob.Yearly[yr] != sec {
				return false
			}
		}
	}
	return true
}

func (a *App) ensureSelfLedgerContribLocked(ledger *ReadingLedger) *DeviceReadingContrib {
	selfID := a.getDeviceID()
	if selfID == "" {
		selfID = "kl-local"
	}
	dev, ok := ledger.Devices[selfID]
	if !ok || dev == nil {
		dev = &DeviceReadingContrib{
			DeviceID: selfID,
			Daily:    make(map[string]int64),
			Books:    make(map[string]*BookTimeContrib),
		}
		ledger.Devices[selfID] = dev
	}
	tel := platformTelemetry()
	dev.DeviceName = a.displayDeviceName()
	dev.ModelCode = tel.ModelCode
	dev.SerialTail = a.getSerialTail()
	if dev.Daily == nil {
		dev.Daily = make(map[string]int64)
	}
	if dev.Books == nil {
		dev.Books = make(map[string]*BookTimeContrib)
	}
	return dev
}

func bookIDForContrib(key string, bk *BookTimeContrib) string {
	if bk != nil && strings.TrimSpace(bk.LastBookID) != "" {
		return strings.TrimSpace(bk.LastBookID)
	}
	if strings.HasPrefix(key, "id:") {
		return strings.TrimSpace(strings.TrimPrefix(key, "id:"))
	}
	return ""
}

func cloneBookTimeContrib(key string, bk *BookTimeContrib) *BookTimeContrib {
	if bk == nil {
		return nil
	}
	cp := &BookTimeContrib{
		Key:        key,
		LastBookID: bk.LastBookID,
		Name:       bk.Name,
		ExtraSec:   bk.ExtraSec,
		Daily:      make(map[string]int64, len(bk.Daily)),
	}
	if cp.Key == "" {
		cp.Key = bk.Key
	}
	for d, sec := range bk.Daily {
		if sec > 0 {
			cp.Daily[d] = sec
		}
	}
	if len(bk.Yearly) > 0 {
		cp.Yearly = make(map[string]int64, len(bk.Yearly))
		for yr, sec := range bk.Yearly {
			if sec > 0 {
				cp.Yearly[yr] = sec
			}
		}
	}
	return cp
}

func mergeObservedHighWaterMark(prev, cur *ReadingSnapshot, reclassifiedByKey map[string]int64) *ReadingSnapshot {
	if prev == nil {
		return cloneReadingSnapshot(cur)
	}
	if cur == nil {
		return cloneReadingSnapshot(prev)
	}
	out := &ReadingSnapshot{
		TotalSec: prev.TotalSec,
		Daily:    make(map[string]int64, len(prev.Daily)+len(cur.Daily)),
		Books:    make(map[string]*BookTimeContrib, len(prev.Books)+len(cur.Books)),
	}
	if cur.TotalSec > out.TotalSec {
		out.TotalSec = cur.TotalSec
	}
	for d, sec := range prev.Daily {
		if sec > 0 {
			out.Daily[d] = sec
		}
	}
	for d, sec := range cur.Daily {
		if sec > out.Daily[d] {
			out.Daily[d] = sec
		}
	}

	outByLastID := make(map[string]string, len(prev.Books))
	for k, bk := range prev.Books {
		if bk == nil {
			continue
		}
		out.Books[k] = cloneBookTimeContrib(k, bk)
		if bid := bookIDForContrib(k, bk); bid != "" {
			if _, exists := outByLastID[bid]; !exists || !strings.HasPrefix(k, "id:") {
				outByLastID[bid] = k
			}
		}
	}

	for canon, curBk := range cur.Books {
		if curBk == nil {
			continue
		}
		targetKey := canon
		dst := out.Books[targetKey]
		if dst == nil && curBk.LastBookID != "" {
			if prevKey, ok := outByLastID[curBk.LastBookID]; ok {
				if strings.HasPrefix(prevKey, "id:") && !strings.HasPrefix(canon, "id:") {
					dst = out.Books[prevKey]
					delete(out.Books, prevKey)
					dst.Key = canon
					out.Books[canon] = dst
					outByLastID[curBk.LastBookID] = canon
					targetKey = canon
				} else {
					targetKey = prevKey
					dst = out.Books[prevKey]
				}
			}
		}
		if dst == nil {
			out.Books[canon] = cloneBookTimeContrib(canon, curBk)
			if bid := bookIDForContrib(canon, curBk); bid != "" {
				outByLastID[bid] = canon
			}
			continue
		}
		if curBk.Name != "" && dst.Name != curBk.Name {
			dst.Name = curBk.Name
		}
		if curBk.LastBookID != "" && dst.LastBookID == "" {
			dst.LastBookID = curBk.LastBookID
		}
		if dst.Daily == nil {
			dst.Daily = make(map[string]int64, len(curBk.Daily))
		}
		for d, sec := range curBk.Daily {
			if sec > dst.Daily[d] {
				dst.Daily[d] = sec
			}
		}
		adjPrevExtra := dst.ExtraSec
		if rec := reclassifiedByKey[canon]; rec > 0 {
			if rec >= adjPrevExtra {
				adjPrevExtra = 0
			} else {
				adjPrevExtra -= rec
			}
		}
		if curBk.ExtraSec > adjPrevExtra {
			dst.ExtraSec = curBk.ExtraSec
		} else {
			dst.ExtraSec = adjPrevExtra
		}
		_ = targetKey
	}
	return out
}

func (a *App) ingestLocalReadingTimeLocked(now time.Time) (ReadingLedger, bool, error) {
	doc, hasDisk := readDiskReadingV2(a.root, now)
	return a.ingestReadingDocLocked(now, doc, hasDisk)
}

func (a *App) ingestReadingDocLocked(now time.Time, doc RawReadingV2, hasDisk bool) (ReadingLedger, bool, error) {
	ledger := loadReadingLedger(a.root)
	dev := a.ensureSelfLedgerContribLocked(&ledger)
	if !hasDisk {
		return ledger, false, nil
	}

	idToCanon, _, idToName := buildShelfBookKeyMaps(a.root)
	curSnap := snapshotFromRawReadingV2(doc, idToCanon, idToName)

	hadPrev := ledger.LastObserved != nil
	prev := ledger.LastObserved
	if prev == nil {
		prev = &ReadingSnapshot{
			TotalSec: 0,
			Daily:    make(map[string]int64),
			Books:    make(map[string]*BookTimeContrib),
		}
	}

	changed := false
	for d, curSec := range curSnap.Daily {
		if delta := curSec - prev.Daily[d]; delta > 0 {
			dev.Daily[d] += delta
			changed = true
		}
	}
	curExtra := curSnap.TotalSec - sumDailyMap(curSnap.Daily)
	if curExtra < 0 {
		curExtra = 0
	}
	prevExtra := prev.TotalSec - sumDailyMap(prev.Daily)
	if prevExtra < 0 {
		prevExtra = 0
	}
	deltaTotal := curSnap.TotalSec - prev.TotalSec
	if deltaExtra := curExtra - prevExtra; deltaExtra > 0 && deltaTotal > 0 {
		if deltaExtra > deltaTotal {
			deltaExtra = deltaTotal
		}
		dev.ExtraTotal += deltaExtra
		changed = true
	}

	prevBookByLastID := make(map[string]*BookTimeContrib, len(prev.Books))
	for k, bk := range prev.Books {
		if bk == nil {
			continue
		}
		if bid := bookIDForContrib(k, bk); bid != "" {
			if _, exists := prevBookByLastID[bid]; !exists || !strings.HasPrefix(k, "id:") {
				prevBookByLastID[bid] = bk
			}
		}
	}
	devBookKeyByLastID := make(map[string]string, len(dev.Books))
	for k, bk := range dev.Books {
		if bk == nil {
			continue
		}
		if bid := bookIDForContrib(k, bk); bid != "" {
			if _, exists := devBookKeyByLastID[bid]; !exists || !strings.HasPrefix(k, "id:") {
				devBookKeyByLastID[bid] = k
			}
		}
	}

	reclassifiedByCanon := make(map[string]int64)
	for canon, curBk := range curSnap.Books {
		prevBk := prev.Books[canon]
		if prevBk == nil && curBk.LastBookID != "" {
			prevBk = prevBookByLastID[curBk.LastBookID]
		}
		var prevBkDaily map[string]int64
		var prevBkExtra int64
		if prevBk != nil {
			prevBkDaily = prevBk.Daily
			prevBkExtra = prevBk.ExtraSec
		}

		targetKey := canon
		targetBk := dev.Books[targetKey]
		if targetBk == nil && curBk.LastBookID != "" {
			if existingKey := devBookKeyByLastID[curBk.LastBookID]; existingKey != "" {
				if strings.HasPrefix(existingKey, "id:") && !strings.HasPrefix(canon, "id:") {
					targetBk = dev.Books[existingKey]
					delete(dev.Books, existingKey)
					if targetBk != nil {
						targetBk.Key = canon
					}
					devBookKeyByLastID[curBk.LastBookID] = canon
					targetKey = canon
				} else {
					targetKey = existingKey
					targetBk = dev.Books[existingKey]
				}
			}
		}
		if targetBk == nil {
			targetBk = &BookTimeContrib{
				Key:        targetKey,
				LastBookID: curBk.LastBookID,
				Name:       curBk.Name,
				Daily:      make(map[string]int64),
			}
		}
		bkChanged := false
		var addedDaily int64
		for d, sec := range curBk.Daily {
			var pSec int64
			if prevBkDaily != nil {
				pSec = prevBkDaily[d]
			}
			if delta := sec - pSec; delta > 0 {
				targetBk.Daily[d] += delta
				addedDaily += delta
				bkChanged = true
			}
		}
		curBkTotal := curBk.ExtraSec + sumDailyMap(curBk.Daily)
		prevBkTotal := prevBkExtra + sumDailyMap(prevBkDaily)
		deltaBkTotal := curBkTotal - prevBkTotal
		if deltaBkExtra := curBk.ExtraSec - prevBkExtra; deltaBkExtra > 0 && deltaBkTotal > 0 {
			if deltaBkExtra > deltaBkTotal {
				deltaBkExtra = deltaBkTotal
			}
			targetBk.ExtraSec += deltaBkExtra
			bkChanged = true
		}
		if prevBkExtra > curBk.ExtraSec && addedDaily > 0 {
			reclassified := prevBkExtra - curBk.ExtraSec
			if reclassified > addedDaily {
				reclassified = addedDaily
			}
			if reclassified > targetBk.ExtraSec {
				reclassified = targetBk.ExtraSec
			}
			if reclassified > 0 {
				targetBk.ExtraSec -= reclassified
				reclassifiedByCanon[canon] = reclassified
				bkChanged = true
			}
		}
		if curBk.Name != "" && targetBk.Name != curBk.Name {
			targetBk.Name = curBk.Name
		}
		if curBk.LastBookID != "" && targetBk.LastBookID == "" {
			targetBk.LastBookID = curBk.LastBookID
		}
		if bkChanged || len(targetBk.Daily) > 0 || targetBk.ExtraSec > 0 {
			dev.Books[targetKey] = targetBk
			if curBk.LastBookID != "" {
				devBookKeyByLastID[curBk.LastBookID] = targetKey
			}
		}
		if bkChanged {
			changed = true
		}
	}

	if changed {
		dev.UpdatedAtUnix = now.Unix()
		ledger.Revision++
	}
	nextObserved := mergeObservedHighWaterMark(ledger.LastObserved, &curSnap, reclassifiedByCanon)
	snapChanged := !hadPrev || !snapshotsEqual(ledger.LastObserved, nextObserved)
	if snapChanged || changed {
		ledger.LastObserved = nextObserved
		if err := saveReadingLedger(a.root, ledger); err != nil {
			return ledger, changed, err
		}
	}
	return ledger, changed, nil
}

// IngestLocalReadingTime records incremental reading time from disk into the per-device CRDT ledger.
func (a *App) IngestLocalReadingTime() error {
	a.readingMu.Lock()
	defer a.readingMu.Unlock()
	_, _, err := a.ingestLocalReadingTimeLocked(time.Now())
	return err
}

func (a *App) getReadingRev() int64 {
	a.readingMu.Lock()
	defer a.readingMu.Unlock()
	ledger, _, _ := a.ingestLocalReadingTimeLocked(time.Now())
	return ledger.Revision
}

func ledgerHasBookYearly(ledger ReadingLedger) bool {
	for _, dev := range ledger.Devices {
		if dev == nil {
			continue
		}
		for _, bk := range dev.Books {
			if bk == nil {
				continue
			}
			for yr, sec := range bk.Yearly {
				if sec > 0 && isFourDigitYear(yr) {
					return true
				}
			}
		}
	}
	return false
}

func (a *App) buildMergedReadingV2(ledger ReadingLedger) RawReadingV2 {
	doc, _ := a.buildMergedReadingV2WithYearExtras(ledger)
	return doc
}

func (a *App) buildMergedReadingV2WithYearExtras(ledger ReadingLedger) (RawReadingV2, map[string]map[string]int64) {
	_, canonToID, idToName := buildShelfBookKeyMaps(a.root)
	doc := RawReadingV2{
		Version: 1,
		Daily:   make(map[string]int64),
		Years:   make(map[int]int64),
		Books:   make(map[string]*RawReadingV2Book),
	}

	type mergedBookAgg struct {
		canon      string
		lastBookID string
		name       string
		extraSec   int64
		daily      map[string]int64
		yearly     map[string]int64
	}
	bookAggs := make(map[string]*mergedBookAgg)

	var extraTotalSum int64
	for _, dev := range ledger.Devices {
		if dev == nil {
			continue
		}
		extraTotalSum += dev.ExtraTotal
		for d, sec := range dev.Daily {
			if sec > 0 && isEightDigits(d) {
				doc.Daily[d] += sec
			}
		}
		for canon, bk := range dev.Books {
			if bk == nil {
				continue
			}
			agg, ok := bookAggs[canon]
			if !ok {
				agg = &mergedBookAgg{
					canon:      canon,
					lastBookID: bk.LastBookID,
					name:       bk.Name,
					daily:      make(map[string]int64),
				}
				bookAggs[canon] = agg
			}
			if agg.lastBookID == "" && bk.LastBookID != "" {
				agg.lastBookID = bk.LastBookID
			}
			if agg.name == "" && bk.Name != "" {
				agg.name = bk.Name
			}
			agg.extraSec += bk.ExtraSec
			for d, sec := range bk.Daily {
				if sec > 0 && isEightDigits(d) {
					agg.daily[d] += sec
				}
			}
			for yr, sec := range bk.Yearly {
				if sec > 0 && isFourDigitYear(yr) {
					if agg.yearly == nil {
						agg.yearly = make(map[string]int64)
					}
					agg.yearly[yr] += sec
				}
			}
		}
	}

	var sumDaily int64
	for d, sec := range doc.Daily {
		if sec <= 0 {
			continue
		}
		sumDaily += sec
		if yr, err := strconv.Atoi(d[:4]); err == nil {
			doc.Years[yr] += sec
		}
	}
	doc.TotalSec = sumDaily + extraTotalSum

	canonKeys := make([]string, 0, len(bookAggs))
	for k := range bookAggs {
		canonKeys = append(canonKeys, k)
	}
	sort.Strings(canonKeys)

	reservedShelfIDs := make(map[string]bool)
	for _, canon := range canonKeys {
		if sid := canonToID[canon]; sid != "" {
			reservedShelfIDs[sid] = true
		}
	}

	bookYearExtraByID := make(map[string]map[string]int64)
	usedIDs := make(map[string]bool)
	for _, canon := range canonKeys {
		agg := bookAggs[canon]
		var sumBkDaily int64
		for _, sec := range agg.daily {
			sumBkDaily += sec
		}
		if sumBkDaily+agg.extraSec <= 0 {
			continue
		}

		targetID := canonToID[canon]
		if targetID == "" {
			var cand string
			if strings.HasPrefix(canon, "id:") {
				cand = strings.TrimSpace(strings.TrimPrefix(canon, "id:"))
			} else if agg.lastBookID != "" {
				cand = strings.TrimSpace(agg.lastBookID)
			}
			if isValidLegadoBookID(cand) && !usedIDs[cand] && !reservedShelfIDs[cand] {
				targetID = cand
			} else {
				targetID = syntheticLegadoBookID(canon, usedIDs)
			}
		}
		if targetID == "" {
			continue
		}
		usedIDs[targetID] = true

		name := agg.name
		if idToName[targetID] != "" {
			name = idToName[targetID]
		}
		if len(agg.yearly) > 0 {
			ym := bookYearExtraByID[targetID]
			if ym == nil {
				ym = make(map[string]int64, len(agg.yearly))
				bookYearExtraByID[targetID] = ym
			}
			for yr, sec := range agg.yearly {
				if sec > 0 {
					ym[yr] += sec
				}
			}
		}
		if existing := doc.Books[targetID]; existing != nil {
			existing.TotalSec += sumBkDaily + agg.extraSec
			for d, sec := range agg.daily {
				existing.Daily[d] += sec
			}
		} else {
			doc.Books[targetID] = &RawReadingV2Book{
				ID:       targetID,
				Name:     name,
				TotalSec: sumBkDaily + agg.extraSec,
				Daily:    agg.daily,
			}
		}
	}
	return doc, bookYearExtraByID
}

func (a *App) writeMergedReadingTimeV2Locked(mergedDoc RawReadingV2, ledger *ReadingLedger) error {
	stateDir := filepath.Join(a.root, "kindle-legado", "data", "source-state")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return err
	}
	v2Path := filepath.Join(stateDir, "reading-time-v2")
	bakPath := filepath.Join(stateDir, "reading-time-v2.pre-sync.bak")
	if fileExists(v2Path) && !fileExists(bakPath) {
		_ = copyFile(v2Path, bakPath, 0o644)
	}

	payload := FormatReadingTimeV2(mergedDoc)
	tmp := v2Path + ".tmp"
	if err := os.WriteFile(tmp, payload, 0o644); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, v2Path); err != nil {
		_ = os.Remove(tmp)
		return err
	}

	idToCanon, _, idToName := buildShelfBookKeyMaps(a.root)
	writtenDoc := mergedDoc
	if parsedDoc, ok := ParseReadingTimeV2Full(payload); ok {
		writtenDoc = parsedDoc
	}
	snap := snapshotFromRawReadingV2(writtenDoc, idToCanon, idToName)
	ledger.LastObserved = &snap
	ledger.PendingFlush = false
	return saveReadingLedger(a.root, *ledger)
}

func (a *App) shelfIDSet() map[string]bool {
	shelf := ReadLegadoShelf(a.root)
	allowed := make(map[string]bool, len(shelf))
	for _, b := range shelf {
		if id := strings.TrimSpace(b.ID); id != "" {
			allowed[id] = true
		}
	}
	return allowed
}

func (a *App) diskReadingV2NeedsRepair() bool {
	v2Path := filepath.Join(a.root, "kindle-legado", "data", "source-state", "reading-time-v2")
	b, err := os.ReadFile(v2Path)
	if err != nil {
		return false
	}
	return validateKindleLegadoReadingTimeV2(b, a.shelfIDSet()) != nil
}

// RepairReadingTimeV2IfNeeded rewrites an invalid on-disk reading-time-v2 (or defers if running)
// while preserving all durations in the per-device ledger.
func (a *App) RepairReadingTimeV2IfNeeded() (bool, error) {
	needInvalidate := false
	defer func() {
		if needInvalidate {
			a.invalidateStatusCache()
		}
	}()
	a.readingMu.Lock()
	defer a.readingMu.Unlock()

	if !a.diskReadingV2NeedsRepair() {
		return false, nil
	}

	now := time.Now()
	ledger, _, err := a.ingestLocalReadingTimeLocked(now)
	if err != nil {
		return false, err
	}
	if hasLegadoNativeReadingStatsSync(a.root) {
		if isLegadoRunningFn() {
			return false, nil
		}
		localDoc, hasDisk := readDiskReadingV2(a.root, now)
		if !hasDisk {
			return false, nil
		}
		if err := a.writeMergedReadingTimeV2Locked(localDoc, &ledger); err != nil {
			return false, err
		}
		needInvalidate = true
		log.Printf("repaired local reading-time-v2 for kindle-legado 0.6.0+ compatibility")
		return true, nil
	}

	mergedDoc := a.buildMergedReadingV2(ledger)
	if isLegadoRunningFn() {
		ledger.PendingFlush = true
		if err := saveReadingLedger(a.root, ledger); err != nil {
			return false, err
		}
		needInvalidate = true
		return false, nil
	}
	if err := a.writeMergedReadingTimeV2Locked(mergedDoc, &ledger); err != nil {
		return false, err
	}
	needInvalidate = true
	log.Printf("repaired reading-time-v2 for kindle-legado compatibility")
	return true, nil
}

func mergeReadingLedgerDevices(dst, remote ReadingLedger) bool {
	changed := false
	for devID, rDev := range remote.Devices {
		if rDev == nil || devID == "" {
			continue
		}
		lDev, exists := dst.Devices[devID]
		if !exists || lDev == nil {
			cp := &DeviceReadingContrib{
				DeviceID:      devID,
				DeviceName:    rDev.DeviceName,
				ModelCode:     rDev.ModelCode,
				SerialTail:    rDev.SerialTail,
				UpdatedAtUnix: rDev.UpdatedAtUnix,
				ExtraTotal:    rDev.ExtraTotal,
				Daily:         make(map[string]int64, len(rDev.Daily)),
				Books:         make(map[string]*BookTimeContrib, len(rDev.Books)),
			}
			for d, sec := range rDev.Daily {
				if sec > 0 {
					cp.Daily[d] = sec
				}
			}
			for canon, rBk := range rDev.Books {
				if rBk == nil {
					continue
				}
				bcp := &BookTimeContrib{
					Key:        canon,
					LastBookID: rBk.LastBookID,
					Name:       rBk.Name,
					ExtraSec:   rBk.ExtraSec,
					Daily:      make(map[string]int64, len(rBk.Daily)),
				}
				for d, sec := range rBk.Daily {
					if sec > 0 {
						bcp.Daily[d] = sec
					}
				}
				if len(rBk.Yearly) > 0 {
					bcp.Yearly = make(map[string]int64, len(rBk.Yearly))
					for yr, sec := range rBk.Yearly {
						if sec > 0 && isFourDigitYear(yr) {
							bcp.Yearly[yr] = sec
						}
					}
				}
				cp.Books[canon] = bcp
			}
			dst.Devices[devID] = cp
			changed = true
			continue
		}

		if rDev.UpdatedAtUnix > lDev.UpdatedAtUnix {
			if rDev.DeviceName != "" {
				lDev.DeviceName = rDev.DeviceName
			}
			if rDev.ModelCode != "" {
				lDev.ModelCode = rDev.ModelCode
			}
			if rDev.SerialTail != "" {
				lDev.SerialTail = rDev.SerialTail
			}
			lDev.UpdatedAtUnix = rDev.UpdatedAtUnix
		}
		if rDev.ExtraTotal > lDev.ExtraTotal {
			lDev.ExtraTotal = rDev.ExtraTotal
			changed = true
		}
		if lDev.Daily == nil {
			lDev.Daily = make(map[string]int64)
		}
		for d, sec := range rDev.Daily {
			if sec > lDev.Daily[d] {
				lDev.Daily[d] = sec
				changed = true
			}
		}
		if lDev.Books == nil {
			lDev.Books = make(map[string]*BookTimeContrib)
		}
		for canon, rBk := range rDev.Books {
			if rBk == nil {
				continue
			}
			lBk := lDev.Books[canon]
			if lBk == nil {
				bcp := &BookTimeContrib{
					Key:        canon,
					LastBookID: rBk.LastBookID,
					Name:       rBk.Name,
					ExtraSec:   rBk.ExtraSec,
					Daily:      make(map[string]int64, len(rBk.Daily)),
				}
				for d, sec := range rBk.Daily {
					if sec > 0 {
						bcp.Daily[d] = sec
					}
				}
				if len(rBk.Yearly) > 0 {
					bcp.Yearly = make(map[string]int64, len(rBk.Yearly))
					for yr, sec := range rBk.Yearly {
						if sec > 0 && isFourDigitYear(yr) {
							bcp.Yearly[yr] = sec
						}
					}
				}
				lDev.Books[canon] = bcp
				changed = true
				continue
			}
			if lBk.Name == "" && rBk.Name != "" {
				lBk.Name = rBk.Name
			}
			if lBk.LastBookID == "" && rBk.LastBookID != "" {
				lBk.LastBookID = rBk.LastBookID
			}
			if rBk.ExtraSec > lBk.ExtraSec {
				lBk.ExtraSec = rBk.ExtraSec
				changed = true
			}
			if lBk.Daily == nil {
				lBk.Daily = make(map[string]int64)
			}
			for d, sec := range rBk.Daily {
				if sec > lBk.Daily[d] {
					lBk.Daily[d] = sec
					changed = true
				}
			}
			for yr, sec := range rBk.Yearly {
				if sec > 0 && isFourDigitYear(yr) {
					if lBk.Yearly == nil {
						lBk.Yearly = make(map[string]int64)
					}
					if sec > lBk.Yearly[yr] {
						lBk.Yearly[yr] = sec
						changed = true
					}
				}
			}
		}
	}
	return changed
}

func hasLegadoNativeReadingStatsSync(root string) bool {
	if !isLegadoAtLeast(root, 0, 6, 0) {
		return false
	}
	stateDir := filepath.Join(root, "kindle-legado", "data", "source-state")
	if fileExists(filepath.Join(stateDir, "reading-time-peers-v1")) || fileExists(filepath.Join(stateDir, "kindle-reading-device.json")) {
		return true
	}
	if b, err := os.ReadFile(legadoWebDavConfigPath(root)); err == nil {
		var m map[string]any
		if json.Unmarshal(b, &m) == nil && m != nil {
			if u, _ := m["url"].(string); strings.TrimSpace(u) != "" {
				return ReadLegadoWebDavSyncContent(root).Library
			}
		}
	}
	return false
}

// Legacy imports were written into reading-time-v2 together with local reading.
// Only the part above the self contribution can cover an import. Compare each
// day independently so an overwrite can extend an old day or add a new one.
// The disk maps belong to this read only; never change ledger contributions.
func mergeImportedDurations(total int64, daily map[string]int64, years map[int]int64,
	selfDaily map[string]int64, selfExtra int64, importedTotal int64, importedDaily map[string]int64) int64 {
	// Older days outside the on-disk window are still included in totals
	// and years. Restore their detail against that undated balance first.
	limit := legadoV2MaxDailyEntries
	if years == nil {
		limit = legadoV2MaxBookDailyEntries
	}
	var oldest string
	if len(daily) >= limit {
		for day := range daily {
			if oldest == "" || day < oldest {
				oldest = day
			}
		}
	}
	extra := importedTotal
	var restored int64
	for day, sec := range importedDaily {
		extra -= sec
		covered := max(daily[day]-selfDaily[day], 0)
		if delta := sec - covered; delta > 0 {
			daily[day] += delta
			if day < oldest {
				restored += delta
				continue
			}
			total += delta
			if years != nil {
				year, _ := strconv.Atoi(day[:4])
				years[year] += delta
			}
		}
	}
	if extra+restored > 0 {
		covered := max(total-(sumDailyMap(daily)-restored)-selfExtra, 0)
		total += max(extra+restored-covered, 0)
	}
	return total
}

func mergeImportedReading(local *RawReadingV2, self *DeviceReadingContrib, imported RawReadingV2) {
	if self == nil {
		self = &DeviceReadingContrib{}
	}
	local.TotalSec = mergeImportedDurations(local.TotalSec, local.Daily, local.Years,
		self.Daily, self.ExtraTotal, imported.TotalSec, imported.Daily)

	selfByID := make(map[string]*BookTimeContrib)
	for key, book := range self.Books {
		id := bookIDForContrib(key, book)
		if book == nil || imported.Books[id] == nil {
			continue
		}
		// An old id: key and a shelf URL can refer to the same local book.
		if prev := selfByID[id]; prev != nil {
			combined := cloneBookTimeContrib(key, prev)
			combined.ExtraSec += book.ExtraSec
			for day, sec := range book.Daily {
				combined.Daily[day] += sec
			}
			book = combined
		}
		selfByID[id] = book
	}
	for id, book := range imported.Books {
		dst := local.Books[id]
		if dst == nil {
			local.Books[id] = book
			continue
		}
		if dst.Name == "" {
			dst.Name = book.Name
		}
		own := selfByID[id]
		if own == nil {
			own = &BookTimeContrib{}
		}
		dst.TotalSec = mergeImportedDurations(dst.TotalSec, dst.Daily, nil,
			own.Daily, own.ExtraSec, book.TotalSec, book.Daily)
	}
}

func (a *App) buildCombinedDiskWithExternalLedger(now time.Time, ledger ReadingLedger) (RawReadingV2, map[string]map[string]int64, bool) {
	local, hasLocal := readDiskReadingV2(a.root, now)
	return a.combineNativeReading(local, hasLocal, ledger)
}

func (a *App) combineNativeReading(local RawReadingV2, hasLocal bool, ledger ReadingLedger) (RawReadingV2, map[string]map[string]int64, bool) {
	// Aggregate sources once so overlapping imports share the same disk coverage.
	external := make(map[string]*DeviceReadingContrib)
	for id, dev := range ledger.Devices {
		if dev != nil && strings.HasPrefix(id, "ext:") {
			external[id] = dev
		}
	}
	var yearExtras map[string]map[string]int64
	if len(external) > 0 {
		var imported RawReadingV2
		imported, yearExtras = a.buildMergedReadingV2WithYearExtras(ReadingLedger{Devices: external})
		if hasLocal {
			mergeImportedReading(&local, ledger.Devices[a.getDeviceID()], imported)
		} else {
			local = imported
		}
	}
	// Peer time is independent and must never offset an import.
	if peers, ok := readPeerReadingV2(a.root); ok {
		if !hasLocal && len(external) == 0 {
			return peers, nil, true
		}
		return mergeRawReadingV2Docs(local, peers), yearExtras, true
	}
	return local, yearExtras, hasLocal || len(external) > 0
}

// MergeReadingLedger merges a remote device's CRDT ledger into local state and writes back when safe.
func (a *App) MergeReadingLedger(remote ReadingLedger) (merged ReadingLedger, changed bool, flushed bool, err error) {
	needInvalidate := false
	defer func() {
		if needInvalidate {
			a.invalidateStatusCache()
		}
	}()
	a.readingMu.Lock()
	defer a.readingMu.Unlock()

	now := time.Now()
	ledger, _, err := a.ingestLocalReadingTimeLocked(now)
	if err != nil {
		return ledger, false, false, err
	}

	changed = mergeReadingLedgerDevices(ledger, remote)
	if changed {
		ledger.Revision++
	}

	if hasLegadoNativeReadingStatsSync(a.root) {
		if ledger.PendingFlush {
			ledger.PendingFlush = false
			changed = true
		}
		if changed {
			err = saveReadingLedger(a.root, ledger)
			needInvalidate = true
		}
		return ledger, changed, false, err
	}

	mergedDoc := a.buildMergedReadingV2(ledger)
	diskDoc, hasDisk := readDiskReadingV2(a.root, now)
	idToCanon, _, idToName := buildShelfBookKeyMaps(a.root)
	mergedSnap := snapshotFromRawReadingV2(mergedDoc, idToCanon, idToName)
	diskSnap := snapshotFromRawReadingV2(diskDoc, idToCanon, idToName)

	needsDiskWrite := !hasDisk || !snapshotsEqual(&mergedSnap, &diskSnap) || a.diskReadingV2NeedsRepair()
	if !needsDiskWrite {
		ledger.PendingFlush = false
		if changed {
			err = saveReadingLedger(a.root, ledger)
		}
		return ledger, changed, false, err
	}

	if isLegadoRunningFn() {
		ledger.PendingFlush = true
		err = saveReadingLedger(a.root, ledger)
		needInvalidate = true
		return ledger, changed, false, err
	}

	if err := a.writeMergedReadingTimeV2Locked(mergedDoc, &ledger); err != nil {
		return ledger, changed, false, err
	}
	needInvalidate = true
	return ledger, changed, true, nil
}

// FlushPendingReadingTime writes merged reading time back to reading-time-v2 once kindle-legado is not running.
func (a *App) FlushPendingReadingTime() (bool, error) {
	needInvalidate := false
	defer func() {
		if needInvalidate {
			a.invalidateStatusCache()
		}
	}()
	a.readingMu.Lock()
	defer a.readingMu.Unlock()

	now := time.Now()
	if hasLegadoNativeReadingStatsSync(a.root) {
		if isLegadoRunningFn() {
			return false, nil
		}
		localDoc, hasDisk := readDiskReadingV2(a.root, now)
		if !hasDisk {
			return false, nil
		}
		ledger := loadReadingLedger(a.root)
		if err := a.writeMergedReadingTimeV2Locked(localDoc, &ledger); err != nil {
			return false, err
		}
		needInvalidate = true
		log.Printf("repaired local reading-time-v2 for kindle-legado 0.6.0+ compatibility")
		return true, nil
	}

	ledger, _, err := a.ingestLocalReadingTimeLocked(now)
	if err != nil {
		return false, err
	}
	if !ledger.PendingFlush || isLegadoRunningFn() {
		return false, nil
	}
	if hasLegadoNativeReadingStatsSync(a.root) {
		ledger.PendingFlush = false
		if err := saveReadingLedger(a.root, ledger); err != nil {
			return false, err
		}
		return false, nil
	}

	mergedDoc := a.buildMergedReadingV2(ledger)
	if err := a.writeMergedReadingTimeV2Locked(mergedDoc, &ledger); err != nil {
		return false, err
	}
	needInvalidate = true
	return true, nil
}

func (a *App) getExportableReadingLedger() (ReadingLedger, error) {
	a.readingMu.Lock()
	defer a.readingMu.Unlock()
	ledger, _, err := a.ingestLocalReadingTimeLocked(time.Now())
	if err != nil {
		return ReadingLedger{}, err
	}
	out := ledger
	out.LastObserved = nil
	return out, nil
}

func (a *App) isPendingReadingFlush() bool {
	a.readingMu.Lock()
	defer a.readingMu.Unlock()
	return loadReadingLedger(a.root).PendingFlush
}

// Use the same disk snapshot for ingest and deduplication, avoiding a second
// read and parse of reading-time-v2 and a race with the reader updating it.
func (a *App) readingOverviewSnapshot(now time.Time) (ReadingLedger, RawReadingV2, bool) {
	a.readingMu.Lock()
	defer a.readingMu.Unlock()
	local, ok := readDiskReadingV2(a.root, now)
	ledger, _, _ := a.ingestReadingDocLocked(now, local, ok)
	return ledger, local, ok
}

func (a *App) getMergedReadingTime(now time.Time) ReadingTime {
	ledger, local, hasLocal := a.readingOverviewSnapshot(now)

	if hasLegadoNativeReadingStatsSync(a.root) {
		if doc, _, ok := a.combineNativeReading(local, hasLocal, ledger); ok {
			b := formatReadingTimeV2(doc, false)
			return parseReadingTimeV2Bytes(b, now)
		}
	}
	if len(ledger.Devices) <= 1 && !ledger.PendingFlush {
		return ReadLegadoReadingTime(a.root, now)
	}
	doc := a.buildMergedReadingV2(ledger)
	b := FormatReadingTimeV2(doc)
	return parseReadingTimeV2Bytes(b, now)
}

func (a *App) getMergedReadingStats(now time.Time) (ReadingStatsResponse, []DeviceReadingSummary, bool) {
	return a.getMergedReadingStatsWithShelf(now, nil)
}

func (a *App) getMergedReadingStatsWithShelf(now time.Time, shelf []ShelfBook) (ReadingStatsResponse, []DeviceReadingSummary, bool) {
	resolveShelf := func() []ShelfBook {
		if shelf == nil {
			shelf = ReadLegadoShelf(a.root)
		}
		return shelf
	}
	ledger, local, hasLocal := a.readingOverviewSnapshot(now)

	selfID := a.getDeviceID()
	todayStr := now.Format("20060102")
	summaries := make([]DeviceReadingSummary, 0, len(ledger.Devices))
	for id, dev := range ledger.Devices {
		if dev == nil {
			continue
		}
		tot := sumDailyMap(dev.Daily) + dev.ExtraTotal
		name := dev.DeviceName
		if name == "" {
			name = id
		}
		summaries = append(summaries, DeviceReadingSummary{
			DeviceID:      id,
			DeviceName:    name,
			ModelCode:     dev.ModelCode,
			SerialTail:    dev.SerialTail,
			TodaySec:      dev.Daily[todayStr],
			TotalSec:      tot,
			UpdatedAtUnix: dev.UpdatedAtUnix,
			IsSelf:        id == selfID,
			IsExternal:    strings.HasPrefix(id, "ext:"),
		})
	}
	sort.Slice(summaries, func(i, j int) bool {
		if summaries[i].IsSelf != summaries[j].IsSelf {
			return summaries[i].IsSelf
		}
		if summaries[i].TotalSec != summaries[j].TotalSec {
			return summaries[i].TotalSec > summaries[j].TotalSec
		}
		return summaries[i].DeviceID < summaries[j].DeviceID
	})

	if hasLegadoNativeReadingStatsSync(a.root) {
		if doc, bookYearExtraByID, ok := a.combineNativeReading(local, hasLocal, ledger); ok {
			curYear := now.Format("2006")
			curYearExtras := make(map[string]int64)
			for id, ym := range bookYearExtraByID {
				if sec := ym[curYear]; sec > 0 {
					curYearExtras[id] = sec
				}
			}
			b := formatReadingTimeV2(doc, false)
			if stats, ok := parseReadingStatsV2WithYearExtras(b, resolveShelf(), now, curYearExtras); ok {
				return stats, summaries, false
			}
		}
	}
	if len(ledger.Devices) <= 1 && !ledger.PendingFlush && !ledgerHasBookYearly(ledger) {
		return readLegadoReadingStatsWithShelf(a.root, shelf, now), summaries, false
	}
	doc, bookYearExtraByID := a.buildMergedReadingV2WithYearExtras(ledger)
	curYear := now.Format("2006")
	curYearExtras := make(map[string]int64)
	for id, ym := range bookYearExtraByID {
		if sec := ym[curYear]; sec > 0 {
			curYearExtras[id] = sec
		}
	}
	b := formatReadingTimeV2(doc, false)
	if stats, ok := parseReadingStatsV2WithYearExtras(b, resolveShelf(), now, curYearExtras); ok {
		return stats, summaries, ledger.PendingFlush
	}
	return readLegadoReadingStatsWithShelf(a.root, shelf, now), summaries, ledger.PendingFlush
}
