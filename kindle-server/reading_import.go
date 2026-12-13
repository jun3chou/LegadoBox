package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

const (
	readingImportSchemaV1 = "legadobox-reading-import-v1"
	maxImportBodyBytes    = 4 << 20
	maxImportBooks        = 2000
	maxImportSnapshots    = 2
	maxDailySecLimit      = 86400
	maxBookTotalSecLimit  = 10 * 365 * 86400
	maxAllTotalSecLimit   = 100 * 365 * 86400
)

var (
	reImportSourceID   = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)
	reImportBackupID   = regexp.MustCompile(`^[A-Za-z0-9_-]{8,80}$`)
	reCodeFenceExtract = regexp.MustCompile("(?is)```(?:json)?\\s*([\\s\\S]*?)\\s*```")
	reParenZh          = regexp.MustCompile(`（[^）]*）`)
	reParenEn          = regexp.MustCompile(`\([^)]*\)`)
	reAuthorBracket    = regexp.MustCompile(`[\[\(（【][^\]\)）】]{1,12}[\]\)）】]`)
)

var errRollbackLegadoRunning = errors.New("开源阅读正在运行中，请先退出开源阅读后再执行回滚，避免数据被覆盖")

// ReadingImportBookInput represents one book entry in legadobox-reading-import-v1 JSON.
type ReadingImportBookInput struct {
	SourceBookID        string           `json:"sourceBookId"`
	Title               string           `json:"title"`
	Author              string           `json:"author,omitempty"`
	TotalSec            int64            `json:"totalSec"`
	Daily               map[string]int64 `json:"daily,omitempty"`
	Yearly              map[string]int64 `json:"yearly,omitempty"`
	EditionCount        int              `json:"editionCount,omitempty"`
	MergedSourceBookIDs []string         `json:"mergedSourceBookIds,omitempty"`
}

// ReadingImportCandidate represents a backend-matched shelf book candidate for inline binding.
type ReadingImportCandidate struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Author    string `json:"author,omitempty"`
	LocalSec  int64  `json:"localSec"`
	MergedSec int64  `json:"mergedSec,omitempty"`
	Score     int    `json:"score"`
}

// ReadingImportPayload represents the canonical external reading import payload.
type ReadingImportPayload struct {
	Schema        string                   `json:"schema"`
	SourceID      string                   `json:"sourceId"`
	SourceName    string                   `json:"sourceName"`
	ExportedAt    string                   `json:"exportedAt,omitempty"`
	TotalSec      int64                    `json:"totalSec"`
	ExtraTotalSec int64                    `json:"extraTotalSec"`
	Daily         map[string]int64         `json:"daily"`
	Books         []ReadingImportBookInput `json:"books"`
}

// ExternalReadingBook stores a persisted external book entry and its shelf binding.
type ExternalReadingBook struct {
	SourceBookID        string                   `json:"sourceBookId"`
	Title               string                   `json:"title"`
	Author              string                   `json:"author,omitempty"`
	TotalSec            int64                    `json:"totalSec"`
	Daily               map[string]int64         `json:"daily,omitempty"`
	Yearly              map[string]int64         `json:"yearly,omitempty"`
	Target              string                   `json:"target"` // "shelf:<id>" | "standalone" | "skip"
	CanonKey            string                   `json:"canonKey,omitempty"`
	MatchType           string                   `json:"matchType,omitempty"` // "exact" | "fuzzy" | "manual" | "standalone"
	EditionCount        int                      `json:"editionCount,omitempty"`
	MergedSourceBookIDs []string                 `json:"mergedSourceBookIds,omitempty"`
	Candidates          []ReadingImportCandidate `json:"candidates,omitempty"`
}

// ExternalReadingSource stores metadata for one imported external reading platform.
type ExternalReadingSource struct {
	SourceID             string                `json:"sourceId"`
	SourceName           string                `json:"sourceName"`
	ImportedAtUnix       int64                 `json:"importedAtUnix"`
	ExportedAt           string                `json:"exportedAt,omitempty"`
	IncludeExtra         bool                  `json:"includeExtra"`
	CutoffDate           string                `json:"cutoffDate,omitempty"`
	RawExtraTotalSec     int64                 `json:"rawExtraTotalSec"`
	AppliedExtraTotalSec int64                 `json:"appliedExtraTotalSec"`
	Daily                map[string]int64      `json:"daily,omitempty"`
	TotalSec             int64                 `json:"totalSec"`
	Books                []ExternalReadingBook `json:"books,omitempty"`
}

// ExternalReadingStore persists all imported external sources separately from the CRDT ledger.
type ExternalReadingStore struct {
	Version int                               `json:"version"`
	Sources map[string]*ExternalReadingSource `json:"sources"`
}

// ReadingImportBackupMeta records an immutable pre-operation snapshot for safe rollback.
type ReadingImportBackupMeta struct {
	ID               string `json:"id"`
	CreatedAtUnix    int64  `json:"createdAtUnix"`
	Action           string `json:"action"`
	SourceID         string `json:"sourceId,omitempty"`
	SourceName       string `json:"sourceName,omitempty"`
	BeforeTotalSec   int64  `json:"beforeTotalSec"`
	BeforeActiveDays int    `json:"beforeActiveDays"`
	Summary          string `json:"summary"`
	HadReadingTimeV2 bool   `json:"hadReadingTimeV2"`
	HadLedger        bool   `json:"hadLedger"`
	HadImports       bool   `json:"hadImports"`
	SHA256V2         string `json:"sha256V2,omitempty"`
}

// ReadingImportShelfBookView exposes shelf books with non-source reading durations for UI binding and calculation.
type ReadingImportShelfBookView struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Author     string `json:"author,omitempty"`
	IsLocal    bool   `json:"isLocal"`
	LocalSec   int64  `json:"localSec"`
	MergedSec  int64  `json:"mergedSec"`
	CoverFile  string `json:"coverFile,omitempty"`
	HasCover   bool   `json:"hasCover,omitempty"`
	LastOpened int64  `json:"lastOpened,omitempty"`
}

// ReadingImportSourceView summarizes one imported external source for UI status and rematch alerts.
type ReadingImportSourceView struct {
	SourceID             string                `json:"sourceId"`
	SourceName           string                `json:"sourceName"`
	ImportedAtUnix       int64                 `json:"importedAtUnix"`
	ExportedAt           string                `json:"exportedAt,omitempty"`
	IncludeExtra         bool                  `json:"includeExtra"`
	CutoffDate           string                `json:"cutoffDate,omitempty"`
	TotalSec             int64                 `json:"totalSec"`
	AppliedExtraTotalSec int64                 `json:"appliedExtraTotalSec"`
	ActiveDays           int                   `json:"activeDays"`
	BoundCount           int                   `json:"boundCount"`
	StandaloneCount      int                   `json:"standaloneCount"`
	SkippedCount         int                   `json:"skippedCount"`
	RematchableCount     int                   `json:"rematchableCount"`
	RematchTitles        []string              `json:"rematchTitles,omitempty"`
	Books                []ExternalReadingBook `json:"books,omitempty"`
}

// ReadingImportStatusResponse is returned by GET /api/reading-import/status and mutation endpoints.
type ReadingImportStatusResponse struct {
	OK                bool                         `json:"ok"`
	Sources           []ReadingImportSourceView    `json:"sources"`
	Backups           []ReadingImportBackupMeta    `json:"backups"`
	ShelfBooks        []ReadingImportShelfBookView `json:"shelfBooks"`
	TotalRematchable  int                          `json:"totalRematchable"`
	RematchHighlights []string                     `json:"rematchHighlights,omitempty"`
	PendingFlush      bool                         `json:"pendingFlush"`
	LegadoRunning     bool                         `json:"legadoRunning"`
}

// ReadingImportBindingReq specifies a user-confirmed binding for one imported book.
type ReadingImportBindingReq struct {
	SourceBookID string `json:"sourceBookId"`
	Target       string `json:"target"` // "shelf:<id>" | "standalone" | "skip"
}

// ReadingImportPreviewBook is one book entry enriched with automatic shelf match metadata.
type ReadingImportPreviewBook struct {
	SourceBookID        string                   `json:"sourceBookId"`
	Title               string                   `json:"title"`
	Author              string                   `json:"author,omitempty"`
	TotalSec            int64                    `json:"totalSec"`
	Daily               map[string]int64         `json:"daily,omitempty"`
	Yearly              map[string]int64         `json:"yearly,omitempty"`
	MatchType           string                   `json:"matchType"` // "exact" | "fuzzy" | "standalone"
	Target              string                   `json:"target"`    // "shelf:<id>" | "standalone"
	MatchedShelfID      string                   `json:"matchedShelfId,omitempty"`
	MatchedName         string                   `json:"matchedName,omitempty"`
	MatchedBaseSec      int64                    `json:"matchedBaseSec,omitempty"`
	EditionCount        int                      `json:"editionCount,omitempty"`
	MergedSourceBookIDs []string                 `json:"mergedSourceBookIds,omitempty"`
	Candidates          []ReadingImportCandidate `json:"candidates,omitempty"`
}

func readingImportsPath(root string) string {
	return filepath.Join(root, "legado-box", "reading-imports.json")
}

func readingImportBackupsDir(root string) string {
	return filepath.Join(root, "legado-box", "reading-import-backups")
}

func loadExternalReadingStore(root string) ExternalReadingStore {
	b, err := os.ReadFile(readingImportsPath(root))
	if err != nil {
		return ExternalReadingStore{
			Version: 1,
			Sources: make(map[string]*ExternalReadingSource),
		}
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return ExternalReadingStore{
			Version: 1,
			Sources: make(map[string]*ExternalReadingSource),
		}
	}
	var store ExternalReadingStore
	if err := json.Unmarshal(trimmed, &store); err != nil {
		return ExternalReadingStore{
			Version: 1,
			Sources: make(map[string]*ExternalReadingSource),
		}
	}
	if store.Version <= 0 {
		store.Version = 1
	}
	if store.Sources == nil {
		store.Sources = make(map[string]*ExternalReadingSource)
	}
	for id, src := range store.Sources {
		if src == nil {
			delete(store.Sources, id)
			continue
		}
		if src.SourceID == "" {
			src.SourceID = id
		}
		if src.Daily == nil {
			src.Daily = make(map[string]int64)
		}
	}
	return store
}

func saveExternalReadingStore(root string, store ExternalReadingStore) error {
	p := readingImportsPath(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("创建外部导入记录目录失败: %w", err)
	}
	return writeJSONAtomic(p, store)
}

func extractReadingImportJSONBytes(raw []byte) ([]byte, error) {
	text := strings.TrimSpace(string(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})))
	if text == "" {
		return nil, errors.New("导入内容为空")
	}
	if m := reCodeFenceExtract.FindStringSubmatch(text); len(m) == 2 {
		text = strings.TrimSpace(m[1])
	}
	if !strings.HasPrefix(text, "{") {
		start := strings.IndexByte(text, '{')
		end := strings.LastIndexByte(text, '}')
		if start < 0 || end <= start {
			return nil, errors.New("未检测到有效的 JSON 对象（需以 { ... } 包裹）")
		}
		text = strings.TrimSpace(text[start : end+1])
	}
	return []byte(text), nil
}

func sanitizeImportText(s string, maxRunes int) string {
	var b strings.Builder
	for _, r := range s {
		if r == '\r' || r == '\n' || r == '\t' || unicode.IsControl(r) {
			b.WriteRune(' ')
			continue
		}
		b.WriteRune(r)
	}
	cleaned := strings.Join(strings.Fields(b.String()), " ")
	runes := []rune(cleaned)
	if maxRunes > 0 && len(runes) > maxRunes {
		cleaned = string(runes[:maxRunes])
	}
	return strings.TrimSpace(cleaned)
}

func stableBookHash8(parts ...string) string {
	h := sha256.New()
	for i, p := range parts {
		if i > 0 {
			_, _ = h.Write([]byte{'|'})
		}
		_, _ = h.Write([]byte(p))
	}
	return hex.EncodeToString(h.Sum(nil))[:8]
}

func stableBookHash12(parts ...string) string {
	h := sha256.New()
	for i, p := range parts {
		if i > 0 {
			_, _ = h.Write([]byte{'|'})
		}
		_, _ = h.Write([]byte(p))
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

func isFourDigitYear(s string) bool {
	if len(s) != 4 {
		return false
	}
	for i := 0; i < 4; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	yr := int(s[0]-'0')*1000 + int(s[1]-'0')*100 + int(s[2]-'0')*10 + int(s[3]-'0')
	return yr >= 1990 && yr <= 2100
}

func sumYearlyMap(m map[string]int64) int64 {
	var sum int64
	for yr, sec := range m {
		if sec > 0 && isFourDigitYear(yr) {
			sum += sec
		}
	}
	return sum
}

func extDeviceID(sourceID string) string {
	return "ext:" + sourceID
}

func extBookCanonKey(sourceID, sourceBookID string) string {
	return "ext:" + sourceID + ":" + stableBookHash8(sourceID, sourceBookID)
}

func extBookLastID(sourceID, sourceBookID string) string {
	sum := sha256.Sum256([]byte("legadobox:ext:" + sourceID + "\x00" + sourceBookID))
	return hex.EncodeToString(sum[:16])
}

// ParseAndValidateReadingImport parses raw JSON/fenced text and validates legadobox-reading-import-v1 invariants.
func ParseAndValidateReadingImport(raw []byte) (*ReadingImportPayload, error) {
	jsonBytes, err := extractReadingImportJSONBytes(raw)
	if err != nil {
		return nil, err
	}
	var payload ReadingImportPayload
	dec := json.NewDecoder(bytes.NewReader(jsonBytes))
	if err := dec.Decode(&payload); err != nil {
		return nil, fmt.Errorf("JSON 解析失败，请确认格式正确且所有时长为整数秒: %w", err)
	}
	return ValidateReadingImportPayload(payload)
}

// ValidateReadingImportPayload enforces schema, unit, date, and bounds invariants on an external reading import.
func ValidateReadingImportPayload(in ReadingImportPayload) (*ReadingImportPayload, error) {
	schema := strings.TrimSpace(in.Schema)
	if schema != readingImportSchemaV1 {
		if schema == "" {
			return nil, fmt.Errorf("缺少 schema 字段，必须为 %q", readingImportSchemaV1)
		}
		return nil, fmt.Errorf("不支持的 schema %q，必须为 %q", schema, readingImportSchemaV1)
	}

	sourceID := strings.ToLower(strings.TrimSpace(in.SourceID))
	if !reImportSourceID.MatchString(sourceID) || sourceID == "self" || sourceID == "kl-local" {
		return nil, fmt.Errorf("无效的 sourceId %q（仅允许小写字母、数字、-_，长度 1–32，且不可为 self）", in.SourceID)
	}

	sourceName := sanitizeImportText(in.SourceName, 40)
	if sourceName == "" {
		if sourceID == "weread" {
			sourceName = "微信读书"
		} else {
			sourceName = sourceID
		}
	}

	cleanDaily := make(map[string]int64, len(in.Daily))
	var sumDaily int64
	for k, sec := range in.Daily {
		key := strings.TrimSpace(k)
		if !isEightDigits(key) {
			return nil, fmt.Errorf("daily 中包含无效日期键 %q（须为 8 位 YYYYMMDD）", k)
		}
		dt, err := time.Parse("20060102", key)
		if err != nil || dt.Year() < 1990 || dt.Year() > 2100 {
			return nil, fmt.Errorf("daily 中包含非法日历日期 %q", k)
		}
		if sec < 0 {
			return nil, fmt.Errorf("daily[%s] 时长不能为负数（%d）", key, sec)
		}
		if sec > maxDailySecLimit {
			return nil, fmt.Errorf("daily[%s] 时长 %d 秒超过单日 24 小时上限，疑似单位错误（如毫秒），请核对为整数秒", key, sec)
		}
		if sec > 0 {
			cleanDaily[key] = sec
			sumDaily += sec
		}
	}

	if in.TotalSec < 0 || in.ExtraTotalSec < 0 {
		return nil, errors.New("totalSec 和 extraTotalSec 不能为负数")
	}
	if in.TotalSec > maxAllTotalSecLimit || in.ExtraTotalSec > maxAllTotalSecLimit {
		return nil, errors.New("总阅读时长超出合理上限，疑似单位错误（如毫秒），请确认单位为整数秒")
	}

	extraTotal := in.ExtraTotalSec
	if extraTotal == 0 && in.TotalSec > sumDaily {
		extraTotal = in.TotalSec - sumDaily
	}
	canonicalTotal := sumDaily + extraTotal

	if len(in.Books) > maxImportBooks {
		return nil, fmt.Errorf("单次导入书籍数量（%d）超过上限 %d", len(in.Books), maxImportBooks)
	}

	dedupBooks := make(map[string]ReadingImportBookInput, len(in.Books))
	bookOrder := make([]string, 0, len(in.Books))
	for i, b := range in.Books {
		title := sanitizeImportText(b.Title, 120)
		if title == "" {
			return nil, fmt.Errorf("第 %d 本书缺少有效书名", i+1)
		}
		if b.TotalSec < 0 {
			return nil, fmt.Errorf("《%s》的 totalSec 不能为负数", title)
		}
		var cleanBookDaily map[string]int64
		var sumBookDaily int64
		if len(b.Daily) > 0 {
			cleanBookDaily = make(map[string]int64, len(b.Daily))
			for k, sec := range b.Daily {
				key := strings.TrimSpace(k)
				if !isEightDigits(key) {
					return nil, fmt.Errorf("《%s》daily 中包含无效日期键 %q（须为 8 位 YYYYMMDD）", title, k)
				}
				dt, err := time.Parse("20060102", key)
				if err != nil || dt.Year() < 1990 || dt.Year() > 2100 {
					return nil, fmt.Errorf("《%s》daily 中包含非法日历日期 %q", title, k)
				}
				if sec < 0 {
					return nil, fmt.Errorf("《%s》daily[%s] 时长不能为负数（%d）", title, key, sec)
				}
				if sec > maxDailySecLimit {
					return nil, fmt.Errorf("《%s》daily[%s] 时长 %d 秒超过单日 24 小时上限，疑似单位错误", title, key, sec)
				}
				if sec > 0 {
					cleanBookDaily[key] = sec
					sumBookDaily += sec
				}
			}
			if len(cleanBookDaily) == 0 {
				cleanBookDaily = nil
			}
		}
		bkTotal := b.TotalSec
		if bkTotal == 0 && sumBookDaily > 0 {
			bkTotal = sumBookDaily
		}
		var cleanBookYearly map[string]int64
		var sumBookYearly int64
		if len(b.Yearly) > 0 {
			cleanBookYearly = make(map[string]int64, len(b.Yearly))
			for k, sec := range b.Yearly {
				key := strings.TrimSpace(k)
				if !isFourDigitYear(key) {
					return nil, fmt.Errorf("《%s》yearly 中包含无效年份键 %q（须为 4 位年份）", title, k)
				}
				if sec < 0 {
					return nil, fmt.Errorf("《%s》yearly[%s] 时长不能为负数（%d）", title, key, sec)
				}
				if sec > maxBookTotalSecLimit {
					return nil, fmt.Errorf("《%s》yearly[%s] 时长 %d 超出上限，疑似单位错误", title, key, sec)
				}
				if sec > 0 {
					cleanBookYearly[key] = sec
					sumBookYearly += sec
				}
			}
			if len(cleanBookYearly) == 0 {
				cleanBookYearly = nil
			}
		}
		if sumBookYearly > maxBookTotalSecLimit {
			return nil, fmt.Errorf("《%s》各年时长之和 (%d) 超出上限，疑似单位错误", title, sumBookYearly)
		}
		if bkTotal < sumBookYearly {
			bkTotal = sumBookYearly
		}
		if sumBookDaily > maxBookTotalSecLimit || bkTotal > maxBookTotalSecLimit {
			return nil, fmt.Errorf("《%s》的 totalSec (%d) 超出上限，疑似单位错误，请核对为整数秒", title, bkTotal)
		}
		if bkTotal < sumBookDaily {
			return nil, fmt.Errorf("《%s》按日时长之和(%d)大于 totalSec(%d)", title, sumBookDaily, bkTotal)
		}
		author := sanitizeImportText(b.Author, 80)
		sbID := sanitizeImportText(b.SourceBookID, 80)
		if sbID == "" {
			sbID = "auto_" + stableBookHash12(normalizeImportTitle(title), normalizeImportAuthor(author))
		}
		if prev, exists := dedupBooks[sbID]; exists {
			if len(cleanBookDaily) > 0 {
				if prev.Daily == nil {
					prev.Daily = make(map[string]int64, len(cleanBookDaily))
				}
				for d, sec := range cleanBookDaily {
					if sec > prev.Daily[d] {
						prev.Daily[d] = sec
					}
				}
			}
			if len(cleanBookYearly) > 0 {
				if prev.Yearly == nil {
					prev.Yearly = make(map[string]int64, len(cleanBookYearly))
				}
				for yr, sec := range cleanBookYearly {
					if sec > prev.Yearly[yr] {
						prev.Yearly[yr] = sec
					}
				}
			}
			mergedDailySum := sumDailyMap(prev.Daily)
			mergedYearlySum := sumYearlyMap(prev.Yearly)
			if bkTotal > prev.TotalSec {
				prev.TotalSec = bkTotal
			}
			if mergedDailySum > prev.TotalSec {
				prev.TotalSec = mergedDailySum
			}
			if mergedYearlySum > prev.TotalSec {
				prev.TotalSec = mergedYearlySum
			}
			if prev.Title == "" {
				prev.Title = title
			}
			if prev.Author == "" && author != "" {
				prev.Author = author
			}
			if b.EditionCount > prev.EditionCount {
				prev.EditionCount = b.EditionCount
			}
			prev.MergedSourceBookIDs = appendUniqueStrings(prev.MergedSourceBookIDs, b.MergedSourceBookIDs)
			dedupBooks[sbID] = prev
		} else {
			edCnt := b.EditionCount
			if edCnt <= 0 {
				edCnt = 1
			}
			dedupBooks[sbID] = ReadingImportBookInput{
				SourceBookID:        sbID,
				Title:               title,
				Author:              author,
				TotalSec:            bkTotal,
				Daily:               cleanBookDaily,
				Yearly:              cleanBookYearly,
				EditionCount:        edCnt,
				MergedSourceBookIDs: appendUniqueStrings(nil, b.MergedSourceBookIDs),
			}
			bookOrder = append(bookOrder, sbID)
		}
	}

	// Consolidate distinct editions/translators of the same work in input order.
	cleanBooks := make([]ReadingImportBookInput, 0, len(bookOrder))
	cleanNormTitles := make([]string, 0, len(bookOrder))
	for _, id := range bookOrder {
		entry := dedupBooks[id]
		normT := normalizeImportTitle(entry.Title)
		mergedIdx := -1
		if normT != "" {
			for gi := range cleanBooks {
				if cleanNormTitles[gi] == normT && authorsCompatible(entry.Author, cleanBooks[gi].Author) {
					mergedIdx = gi
					break
				}
			}
		}
		if mergedIdx < 0 {
			if len(entry.MergedSourceBookIDs) <= 1 && entry.EditionCount <= 1 {
				entry.EditionCount = 0
				entry.MergedSourceBookIDs = nil
			}
			cleanBooks = append(cleanBooks, entry)
			cleanNormTitles = append(cleanNormTitles, normT)
			continue
		}

		grp := &cleanBooks[mergedIdx]
		combinedSec := grp.TotalSec + entry.TotalSec
		if combinedSec > maxBookTotalSecLimit {
			return nil, fmt.Errorf("《%s》多版本累计 totalSec (%d) 超出上限，请核对单位", grp.Title, combinedSec)
		}
		if len(entry.Daily) > 0 {
			if grp.Daily == nil {
				grp.Daily = make(map[string]int64, len(entry.Daily))
			}
			for d, sec := range entry.Daily {
				if sec <= 0 {
					continue
				}
				grp.Daily[d] += sec
				if grp.Daily[d] > maxDailySecLimit {
					grp.Daily[d] = maxDailySecLimit
				}
			}
		}
		if len(entry.Yearly) > 0 {
			if grp.Yearly == nil {
				grp.Yearly = make(map[string]int64, len(entry.Yearly))
			}
			for yr, sec := range entry.Yearly {
				if sec <= 0 {
					continue
				}
				grp.Yearly[yr] += sec
				if grp.Yearly[yr] > maxBookTotalSecLimit {
					grp.Yearly[yr] = maxBookTotalSecLimit
				}
			}
		}
		if ys := sumYearlyMap(grp.Yearly); ys > combinedSec {
			if ys > maxBookTotalSecLimit {
				return nil, fmt.Errorf("《%s》多版本各年时长之和 (%d) 超出上限，请核对单位", grp.Title, ys)
			}
			combinedSec = ys
		}
		grpEd := grp.EditionCount
		if grpEd <= 0 {
			grpEd = 1
		}
		entEd := entry.EditionCount
		if entEd <= 0 {
			entEd = 1
		}
		allIDs := appendUniqueStrings(appendUniqueStrings([]string{grp.SourceBookID}, grp.MergedSourceBookIDs), append([]string{entry.SourceBookID}, entry.MergedSourceBookIDs...))
		if entry.TotalSec > grp.TotalSec {
			bestAuthor := entry.Author
			if bestAuthor == "" {
				bestAuthor = grp.Author
			}
			grp.SourceBookID = entry.SourceBookID
			grp.Title = entry.Title
			grp.Author = bestAuthor
		} else if grp.Author == "" && entry.Author != "" {
			grp.Author = entry.Author
		}
		grp.TotalSec = combinedSec
		grp.EditionCount = grpEd + entEd
		grp.MergedSourceBookIDs = allIDs
	}

	if sumDaily == 0 && extraTotal == 0 && len(cleanBooks) == 0 {
		return nil, errors.New("未找到任何有效的阅读时长或书籍记录")
	}

	return &ReadingImportPayload{
		Schema:        readingImportSchemaV1,
		SourceID:      sourceID,
		SourceName:    sourceName,
		ExportedAt:    sanitizeImportText(in.ExportedAt, 48),
		TotalSec:      canonicalTotal,
		ExtraTotalSec: extraTotal,
		Daily:         cleanDaily,
		Books:         cleanBooks,
	}, nil
}

func normalizeImportTitle(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = reParenZh.ReplaceAllString(s, "")
	s = reParenEn.ReplaceAllString(s, "")
	if idx := strings.IndexAny(s, "：:"); idx > 0 {
		s = s[:idx]
	}
	var b strings.Builder
	for _, r := range s {
		if unicode.IsSpace(r) || strings.ContainsRune("·—-_,.，。！？!?;\"'“”‘’《》〈〉「」『』", r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func normalizeImportAuthor(s string) string {
	stripped := strings.TrimSpace(reAuthorBracket.ReplaceAllString(s, ""))
	if stripped != "" {
		s = stripped
	}
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if unicode.IsSpace(r) || strings.ContainsRune("·—-_,.，()（）[]【】", r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func authorsCompatible(a, b string) bool {
	na := normalizeImportAuthor(a)
	nb := normalizeImportAuthor(b)
	if na == "" || nb == "" || na == nb {
		return true
	}
	return len([]rune(na)) >= 2 && len([]rune(nb)) >= 2 && (strings.Contains(na, nb) || strings.Contains(nb, na))
}

func appendUniqueStrings(dst []string, items []string) []string {
	for _, it := range items {
		if it == "" {
			continue
		}
		found := false
		for _, existing := range dst {
			if existing == it {
				found = true
				break
			}
		}
		if !found {
			dst = append(dst, it)
		}
	}
	return dst
}

func hasSharedRune(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	set := make(map[rune]bool, len([]rune(a)))
	for _, r := range a {
		set[r] = true
	}
	for _, r := range b {
		if set[r] {
			return true
		}
	}
	return false
}

func firstNRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

func autoMatchShelfBookForImport(title, author string, shelf []ShelfBook) (matchType string, matched *ShelfBook) {
	trimTitle := strings.TrimSpace(title)
	for i := range shelf {
		if strings.TrimSpace(shelf[i].Name) == trimTitle && trimTitle != "" {
			return "exact", &shelf[i]
		}
	}
	normTitle := normalizeImportTitle(trimTitle)
	normAuthor := normalizeImportAuthor(author)
	if normTitle == "" {
		return "standalone", nil
	}
	for i := range shelf {
		sbNorm := normalizeImportTitle(shelf[i].Name)
		if sbNorm == "" {
			continue
		}
		normLen := len([]rune(normTitle))
		sbLen := len([]rune(sbNorm))
		if normTitle == sbNorm || (normLen >= 2 && sbLen >= 2 && (strings.Contains(sbNorm, normTitle) || strings.Contains(normTitle, sbNorm))) {
			return "fuzzy", &shelf[i]
		}
		if normAuthor != "" && normalizeImportAuthor(shelf[i].Author) != "" && authorsCompatible(author, shelf[i].Author) && normLen >= 2 && sbLen >= 2 && firstNRunes(normTitle, 2) == firstNRunes(sbNorm, 2) {
			return "fuzzy", &shelf[i]
		}
	}
	return "standalone", nil
}

func findFuzzyShelfCandidates(title, author string, shelf []ShelfBook, shelfViewByID map[string]ReadingImportShelfBookView) []ReadingImportCandidate {
	trimTitle := strings.TrimSpace(title)
	normTitle := normalizeImportTitle(trimTitle)
	normAuthor := normalizeImportAuthor(author)
	normRunes := []rune(normTitle)
	normLen := len(normRunes)

	var bigrams []string
	if normLen >= 2 {
		seen := make(map[string]bool, normLen-1)
		for i := 0; i <= normLen-2; i++ {
			g := string(normRunes[i : i+2])
			if !seen[g] {
				seen[g] = true
				bigrams = append(bigrams, g)
			}
		}
	}

	candidates := make([]ReadingImportCandidate, 0, 6)
	for _, sb := range shelf {
		sbTrim := strings.TrimSpace(sb.Name)
		sbNorm := normalizeImportTitle(sbTrim)
		sbLen := len([]rune(sbNorm))
		sbAuth := normalizeImportAuthor(sb.Author)

		score := 0
		switch {
		case trimTitle != "" && sbTrim == trimTitle:
			score = 100
		case normTitle != "" && sbNorm == normTitle:
			score = 90
		case normLen >= 2 && sbLen >= 2 && (strings.Contains(sbNorm, normTitle) || strings.Contains(normTitle, sbNorm)):
			score = 75
		default:
			if len(bigrams) > 0 && sbLen >= 2 {
				shared := 0
				for _, g := range bigrams {
					if strings.Contains(sbNorm, g) {
						shared++
					}
				}
				minLen := normLen
				if sbLen < minLen {
					minLen = sbLen
				}
				if shared >= 2 || (shared >= 1 && minLen <= 3) {
					score = 40 + shared*5
				}
			}
			if score == 0 && normAuthor != "" && sbAuth != "" && authorsCompatible(author, sb.Author) && hasSharedRune(normTitle, sbNorm) {
				score = 45
			}
		}
		if score <= 0 {
			continue
		}
		var localSec, mergedSec int64
		if sv, ok := shelfViewByID[sb.ID]; ok {
			localSec = sv.LocalSec
			mergedSec = sv.MergedSec
		}
		candidates = append(candidates, ReadingImportCandidate{
			ID:        sb.ID,
			Name:      sb.Name,
			Author:    sb.Author,
			LocalSec:  localSec,
			MergedSec: mergedSec,
			Score:     score,
		})
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].Score != candidates[j].Score {
			return candidates[i].Score > candidates[j].Score
		}
		if candidates[i].MergedSec != candidates[j].MergedSec {
			return candidates[i].MergedSec > candidates[j].MergedSec
		}
		if candidates[i].LocalSec != candidates[j].LocalSec {
			return candidates[i].LocalSec > candidates[j].LocalSec
		}
		return candidates[i].Name < candidates[j].Name
	})
	if len(candidates) > 6 {
		candidates = candidates[:6]
	}
	return candidates
}

func shelfBookCanonKey(b ShelfBook) string {
	if strings.HasPrefix(b.BookURL, "local://") {
		return strings.TrimSpace(b.BookURL)
	}
	if strings.TrimSpace(b.BookURL) != "" {
		return "online:" + strings.TrimSpace(b.Source) + "|" + strings.TrimSpace(b.BookURL)
	}
	return "id:" + strings.TrimSpace(b.ID)
}

func computeLedgerBookDurations(ledger ReadingLedger, excludeDeviceID string) (totalByCanon map[string]int64, nonExtByCanon map[string]int64) {
	totalByCanon = make(map[string]int64)
	nonExtByCanon = make(map[string]int64)
	for devID, dev := range ledger.Devices {
		if dev == nil || (excludeDeviceID != "" && devID == excludeDeviceID) {
			continue
		}
		isExt := strings.HasPrefix(devID, "ext:")
		for canon, bk := range dev.Books {
			if bk == nil {
				continue
			}
			sec := bk.ExtraSec + sumDailyMap(bk.Daily)
			if sec <= 0 {
				continue
			}
			totalByCanon[canon] += sec
			if !isExt {
				nonExtByCanon[canon] += sec
			}
		}
	}
	return totalByCanon, nonExtByCanon
}

func buildShelfViewsLocked(root string, ledger ReadingLedger, excludeSourceID string) []ReadingImportShelfBookView {
	shelf := ReadLegadoShelf(root)
	exclDev := ""
	if excludeSourceID != "" {
		exclDev = extDeviceID(excludeSourceID)
	}
	totalByCanon, nonExtByCanon := computeLedgerBookDurations(ledger, exclDev)

	views := make([]ReadingImportShelfBookView, 0, len(shelf))
	for _, sb := range shelf {
		canon := shelfBookCanonKey(sb)
		views = append(views, ReadingImportShelfBookView{
			ID:         sb.ID,
			Name:       sb.Name,
			Author:     sb.Author,
			IsLocal:    sb.IsLocal,
			LocalSec:   nonExtByCanon[canon],
			MergedSec:  totalByCanon[canon],
			CoverFile:  sb.CoverFile,
			HasCover:   sb.HasCover,
			LastOpened: sb.LastOpened,
		})
	}
	return views
}

func buildExternalDeviceContrib(src *ExternalReadingSource, shelfByID map[string]ShelfBook) *DeviceReadingContrib {
	dev := &DeviceReadingContrib{
		DeviceID:      extDeviceID(src.SourceID),
		DeviceName:    src.SourceName,
		UpdatedAtUnix: src.ImportedAtUnix,
		ExtraTotal:    src.AppliedExtraTotalSec,
		Daily:         make(map[string]int64, len(src.Daily)),
		Books:         make(map[string]*BookTimeContrib, len(src.Books)),
	}
	for d, sec := range src.Daily {
		if sec > 0 && isEightDigits(d) {
			dev.Daily[d] = sec
		}
	}
	for _, bk := range src.Books {
		if bk.Target == "skip" || bk.TotalSec <= 0 {
			continue
		}
		var canon, lastBookID, name string
		if strings.HasPrefix(bk.Target, "shelf:") {
			shelfID := strings.TrimPrefix(bk.Target, "shelf:")
			if sb, ok := shelfByID[shelfID]; ok {
				canon = shelfBookCanonKey(sb)
				lastBookID = sb.ID
				name = sb.Name
			} else if bk.CanonKey != "" {
				canon = bk.CanonKey
				lastBookID = shelfID
				name = bk.Title
			} else {
				canon = "id:" + shelfID
				lastBookID = shelfID
				name = bk.Title
			}
		} else {
			canon = extBookCanonKey(src.SourceID, bk.SourceBookID)
			lastBookID = extBookLastID(src.SourceID, bk.SourceBookID)
			name = bk.Title
		}
		if canon == "" {
			continue
		}
		bookDailySum := sumDailyMap(bk.Daily)
		bookExtra := bk.TotalSec - bookDailySum
		if bookExtra < 0 {
			bookExtra = 0
		}
		dailyByYear := make(map[string]int64)
		for d, sec := range bk.Daily {
			if sec > 0 && isEightDigits(d) {
				dailyByYear[d[:4]] += sec
			}
		}
		var bookYearlyExtra map[string]int64
		for yr, ySec := range bk.Yearly {
			if ySec <= 0 || !isFourDigitYear(yr) {
				continue
			}
			extraY := ySec - dailyByYear[yr]
			if extraY > 0 {
				if bookYearlyExtra == nil {
					bookYearlyExtra = make(map[string]int64)
				}
				bookYearlyExtra[yr] = extraY
			}
		}
		if prev, exists := dev.Books[canon]; exists {
			prev.ExtraSec += bookExtra
			if len(bk.Daily) > 0 {
				if prev.Daily == nil {
					prev.Daily = make(map[string]int64, len(bk.Daily))
				}
				for d, sec := range bk.Daily {
					if sec > 0 && isEightDigits(d) {
						prev.Daily[d] += sec
					}
				}
			}
			if len(bookYearlyExtra) > 0 {
				if prev.Yearly == nil {
					prev.Yearly = make(map[string]int64, len(bookYearlyExtra))
				}
				for yr, sec := range bookYearlyExtra {
					prev.Yearly[yr] += sec
				}
			}
		} else {
			dailyCopy := make(map[string]int64, len(bk.Daily))
			for d, sec := range bk.Daily {
				if sec > 0 && isEightDigits(d) {
					dailyCopy[d] = sec
				}
			}
			dev.Books[canon] = &BookTimeContrib{
				Key:        canon,
				LastBookID: lastBookID,
				Name:       name,
				ExtraSec:   bookExtra,
				Daily:      dailyCopy,
				Yearly:     bookYearlyExtra,
			}
		}
	}
	return dev
}

func countPositiveDays(m map[string]int64) int {
	n := 0
	for d, sec := range m {
		if sec > 0 && isEightDigits(d) {
			n++
		}
	}
	return n
}

func (a *App) commitExternalImportStateLocked(ledger *ReadingLedger, store ExternalReadingStore, now time.Time) (bool, error) {
	mergedDoc := a.buildMergedReadingV2(*ledger)
	payload := FormatReadingTimeV2(mergedDoc)
	parsed, ok := ParseReadingTimeV2Full(payload)
	wantDays := countPositiveDays(mergedDoc.Daily)
	if wantDays > legadoV2MaxDailyEntries {
		wantDays = legadoV2MaxDailyEntries
	}
	if !ok || parsed.TotalSec < mergedDoc.TotalSec || countPositiveDays(parsed.Daily) != wantDays || validateKindleLegadoReadingTimeV2(payload, a.shelfIDSet()) != nil {
		return false, errors.New("生成 reading-time-v2 往返格式校验失败，已中止写入以保护原有数据")
	}

	if err := saveExternalReadingStore(a.root, store); err != nil {
		return false, err
	}

	if hasLegadoNativeReadingStatsSync(a.root) {
		ledger.PendingFlush = false
		if err := saveReadingLedger(a.root, *ledger); err != nil {
			return false, err
		}
		a.invalidateStatusCache()
		_ = now
		return false, nil
	}

	if isLegadoRunningFn() {
		ledger.PendingFlush = true
		if err := saveReadingLedger(a.root, *ledger); err != nil {
			return false, err
		}
		a.invalidateStatusCache()
		return false, nil
	}

	if err := a.writeMergedReadingTimeV2Locked(mergedDoc, ledger); err != nil {
		return false, err
	}
	a.invalidateStatusCache()
	_ = now
	return true, nil
}

func (a *App) createReadingImportSnapshotLocked(action, sourceID, sourceName, summary string, now time.Time) (ReadingImportBackupMeta, error) {
	backupsRoot := readingImportBackupsDir(a.root)
	if err := os.MkdirAll(backupsRoot, 0o755); err != nil {
		return ReadingImportBackupMeta{}, fmt.Errorf("创建快照目录失败: %w", err)
	}

	baseID := fmt.Sprintf("%s-%03d-%s", now.Format("20060102-150405"), now.Nanosecond()/1e6, action)
	backupID := baseID
	snapDir := filepath.Join(backupsRoot, backupID)
	for i := 1; dirExists(snapDir); i++ {
		backupID = fmt.Sprintf("%s-%d", baseID, i)
		snapDir = filepath.Join(backupsRoot, backupID)
	}
	if err := os.MkdirAll(snapDir, 0o755); err != nil {
		return ReadingImportBackupMeta{}, fmt.Errorf("初始化快照目录失败: %w", err)
	}

	rtStats := ReadLegadoReadingStats(a.root, now)
	meta := ReadingImportBackupMeta{
		ID:               backupID,
		CreatedAtUnix:    now.Unix(),
		Action:           action,
		SourceID:         sourceID,
		SourceName:       sourceName,
		BeforeTotalSec:   rtStats.TotalSec,
		BeforeActiveDays: rtStats.ActiveDays,
		Summary:          summary,
	}

	v2Path := filepath.Join(a.root, "kindle-legado", "data", "source-state", "reading-time-v2")
	if fileExists(v2Path) {
		if err := copyFile(v2Path, filepath.Join(snapDir, "reading-time-v2.bak"), 0o644); err != nil {
			_ = os.RemoveAll(snapDir)
			return ReadingImportBackupMeta{}, fmt.Errorf("备份 reading-time-v2 失败: %w", err)
		}
		meta.HadReadingTimeV2 = true
		if h, err := sha256FileHex(v2Path); err == nil {
			meta.SHA256V2 = h
		}
	}

	lPath := readingLedgerPath(a.root)
	if fileExists(lPath) {
		if err := copyFile(lPath, filepath.Join(snapDir, "reading-ledger.json.bak"), 0o644); err != nil {
			_ = os.RemoveAll(snapDir)
			return ReadingImportBackupMeta{}, fmt.Errorf("备份 reading-ledger.json 失败: %w", err)
		}
		meta.HadLedger = true
	}

	iPath := readingImportsPath(a.root)
	if fileExists(iPath) {
		if err := copyFile(iPath, filepath.Join(snapDir, "reading-imports.json.bak"), 0o644); err != nil {
			_ = os.RemoveAll(snapDir)
			return ReadingImportBackupMeta{}, fmt.Errorf("备份 reading-imports.json 失败: %w", err)
		}
		meta.HadImports = true
	}

	if err := writeJSONAtomic(filepath.Join(snapDir, "meta.json"), meta); err != nil {
		_ = os.RemoveAll(snapDir)
		return ReadingImportBackupMeta{}, fmt.Errorf("写入快照元数据失败: %w", err)
	}

	pruneReadingImportSnapshots(backupsRoot, maxImportSnapshots)
	return meta, nil
}

func pruneReadingImportSnapshots(backupsRoot string, keep int) {
	all := listReadingImportBackupsFromDir(backupsRoot)
	if len(all) <= keep {
		return
	}
	for _, old := range all[keep:] {
		if reImportBackupID.MatchString(old.ID) {
			_ = os.RemoveAll(filepath.Join(backupsRoot, old.ID))
		}
	}
}

func listReadingImportBackupsFromDir(backupsRoot string) []ReadingImportBackupMeta {
	entries, err := os.ReadDir(backupsRoot)
	if err != nil {
		return []ReadingImportBackupMeta{}
	}
	out := make([]ReadingImportBackupMeta, 0, len(entries))
	for _, ent := range entries {
		if !ent.IsDir() || !reImportBackupID.MatchString(ent.Name()) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(backupsRoot, ent.Name(), "meta.json"))
		if err != nil {
			continue
		}
		var m ReadingImportBackupMeta
		if json.Unmarshal(b, &m) == nil && m.ID != "" {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAtUnix != out[j].CreatedAtUnix {
			return out[i].CreatedAtUnix > out[j].CreatedAtUnix
		}
		return out[i].ID > out[j].ID
	})
	return out
}

func (a *App) buildReadingImportStatusLocked(ledger ReadingLedger) ReadingImportStatusResponse {
	store := loadExternalReadingStore(a.root)
	shelf := ReadLegadoShelf(a.root)
	shelfViews := buildShelfViewsLocked(a.root, ledger, "")
	shelfViewByID := make(map[string]ReadingImportShelfBookView, len(shelfViews))
	for _, sv := range shelfViews {
		shelfViewByID[sv.ID] = sv
	}
	backups := listReadingImportBackupsFromDir(readingImportBackupsDir(a.root))

	sourceIDs := make([]string, 0, len(store.Sources))
	for id := range store.Sources {
		sourceIDs = append(sourceIDs, id)
	}
	sort.Slice(sourceIDs, func(i, j int) bool {
		si, sj := store.Sources[sourceIDs[i]], store.Sources[sourceIDs[j]]
		if si.ImportedAtUnix != sj.ImportedAtUnix {
			return si.ImportedAtUnix > sj.ImportedAtUnix
		}
		return si.SourceID < sj.SourceID
	})

	sourceViews := make([]ReadingImportSourceView, 0, len(sourceIDs))
	totalRematch := 0
	highlights := make([]string, 0, 2)
	seenTitle := make(map[string]bool)

	for _, id := range sourceIDs {
		src := store.Sources[id]
		if src == nil {
			continue
		}
		var boundCnt, standaloneCnt, skippedCnt, rematchCnt int
		var rematchTitles []string
		for _, bk := range src.Books {
			switch {
			case bk.Target == "skip":
				skippedCnt++
			case strings.HasPrefix(bk.Target, "shelf:"):
				boundCnt++
			default:
				standaloneCnt++
				if mt, sb := autoMatchShelfBookForImport(bk.Title, bk.Author, shelf); mt != "standalone" && sb != nil {
					rematchCnt++
					if len(rematchTitles) < 3 {
						rematchTitles = append(rematchTitles, sb.Name)
					}
					if len(highlights) < 2 && !seenTitle[sb.Name] {
						seenTitle[sb.Name] = true
						highlights = append(highlights, sb.Name)
					}
				}
			}
		}
		totalRematch += rematchCnt
		viewBooks := make([]ExternalReadingBook, len(src.Books))
		copy(viewBooks, src.Books)
		for i := range viewBooks {
			viewBooks[i].Candidates = findFuzzyShelfCandidates(viewBooks[i].Title, viewBooks[i].Author, shelf, shelfViewByID)
		}
		sourceViews = append(sourceViews, ReadingImportSourceView{
			SourceID:             src.SourceID,
			SourceName:           src.SourceName,
			ImportedAtUnix:       src.ImportedAtUnix,
			ExportedAt:           src.ExportedAt,
			IncludeExtra:         src.IncludeExtra,
			CutoffDate:           src.CutoffDate,
			TotalSec:             src.TotalSec,
			AppliedExtraTotalSec: src.AppliedExtraTotalSec,
			ActiveDays:           countPositiveDays(src.Daily),
			BoundCount:           boundCnt,
			StandaloneCount:      standaloneCnt,
			SkippedCount:         skippedCnt,
			RematchableCount:     rematchCnt,
			RematchTitles:        rematchTitles,
			Books:                viewBooks,
		})
	}

	return ReadingImportStatusResponse{
		OK:                true,
		Sources:           sourceViews,
		Backups:           backups,
		ShelfBooks:        shelfViews,
		TotalRematchable:  totalRematch,
		RematchHighlights: highlights,
		PendingFlush:      ledger.PendingFlush,
		LegadoRunning:     isLegadoRunningFn(),
	}
}

func formatCutoffYYYYMMDD(raw string) (ymd string, iso string, err error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", "", nil
	}
	if strings.Contains(s, "-") {
		dt, err := time.Parse("2006-01-02", s)
		if err != nil {
			return "", "", fmt.Errorf("无效的截断日期 %q（应为 YYYY-MM-DD）", raw)
		}
		return dt.Format("20060102"), dt.Format("2006-01-02"), nil
	}
	if isEightDigits(s) {
		dt, err := time.Parse("20060102", s)
		if err != nil {
			return "", "", fmt.Errorf("无效的截断日期 %q", raw)
		}
		return dt.Format("20060102"), dt.Format("2006-01-02"), nil
	}
	return "", "", fmt.Errorf("无效的截断日期 %q（应为 YYYY-MM-DD）", raw)
}

func formatReadingImportActionDur(sec int64) string {
	if sec <= 0 {
		return "0分钟"
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	if h > 0 && m > 0 {
		return fmt.Sprintf("%d小时%d分", h, m)
	}
	if h > 0 {
		return fmt.Sprintf("%d小时", h)
	}
	if m > 0 {
		return fmt.Sprintf("%d分钟", m)
	}
	return fmt.Sprintf("%d秒", sec)
}

func (a *App) handleReadingImportStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	w.Header().Set("Cache-Control", "no-store")

	a.readingMu.Lock()
	defer a.readingMu.Unlock()
	ledger, _, _ := a.ingestLocalReadingTimeLocked(time.Now())
	resp := a.buildReadingImportStatusLocked(ledger)
	writeJSON(w, http.StatusOK, resp)
}

func (a *App) handleReadingImportPreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	body, err := io.ReadAll(io.LimitReader(r.Body, maxImportBodyBytes+1))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "读取请求失败")
		return
	}
	if len(body) > maxImportBodyBytes {
		writeJSONError(w, http.StatusRequestEntityTooLarge, "导入数据过大（超过 4 MB 上限）")
		return
	}

	var req struct {
		RawText string                `json:"rawText"`
		Data    *ReadingImportPayload `json:"data"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求格式无效")
		return
	}

	var payload *ReadingImportPayload
	switch {
	case strings.TrimSpace(req.RawText) != "":
		payload, err = ParseAndValidateReadingImport([]byte(req.RawText))
	case req.Data != nil:
		payload, err = ValidateReadingImportPayload(*req.Data)
	default:
		err = errors.New("请提供待解析的 JSON 内容")
	}
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	resp := a.buildReadingImportPreviewResponse(payload)
	writeJSON(w, http.StatusOK, resp)
}

func (a *App) buildReadingImportPreviewResponse(payload *ReadingImportPayload) map[string]any {
	a.readingMu.Lock()
	defer a.readingMu.Unlock()
	now := time.Now()
	ledger, _, _ := a.ingestLocalReadingTimeLocked(now)
	shelf := ReadLegadoShelf(a.root)
	shelfViews := buildShelfViewsLocked(a.root, ledger, payload.SourceID)
	shelfViewByID := make(map[string]ReadingImportShelfBookView, len(shelfViews))
	for _, sv := range shelfViews {
		shelfViewByID[sv.ID] = sv
	}

	shelfByID := make(map[string]ShelfBook, len(shelf))
	for _, sb := range shelf {
		shelfByID[sb.ID] = sb
	}
	store := loadExternalReadingStore(a.root)
	prevSrc := store.Sources[payload.SourceID]
	prevByBookID := make(map[string]ExternalReadingBook)
	if prevSrc != nil {
		for _, prevBk := range prevSrc.Books {
			if prevBk.SourceBookID != "" {
				prevByBookID[prevBk.SourceBookID] = prevBk
			}
			for _, mid := range prevBk.MergedSourceBookIDs {
				if mid != "" {
					if _, exists := prevByBookID[mid]; !exists {
						prevByBookID[mid] = prevBk
					}
				}
			}
		}
	}

	preservedBindings := 0
	previewBooks := make([]ReadingImportPreviewBook, 0, len(payload.Books))
	for _, bk := range payload.Books {
		pb := ReadingImportPreviewBook{
			SourceBookID:        bk.SourceBookID,
			Title:               bk.Title,
			Author:              bk.Author,
			TotalSec:            bk.TotalSec,
			Daily:               bk.Daily,
			Yearly:              bk.Yearly,
			MatchType:           "standalone",
			Target:              "standalone",
			EditionCount:        bk.EditionCount,
			MergedSourceBookIDs: bk.MergedSourceBookIDs,
			Candidates:          findFuzzyShelfCandidates(bk.Title, bk.Author, shelf, shelfViewByID),
		}
		var prevBk *ExternalReadingBook
		if p, ok := prevByBookID[bk.SourceBookID]; ok {
			cp := p
			prevBk = &cp
		} else {
			for _, mid := range bk.MergedSourceBookIDs {
				if p, ok := prevByBookID[mid]; ok {
					cp := p
					prevBk = &cp
					break
				}
			}
		}
		appliedPrev := false
		if prevBk != nil {
			switch {
			case prevBk.Target == "skip":
				pb.Target = "skip"
				pb.MatchType = "skip"
				appliedPrev = true
				preservedBindings++
			case strings.HasPrefix(prevBk.Target, "shelf:"):
				sid := strings.TrimPrefix(prevBk.Target, "shelf:")
				if sb, ok := shelfByID[sid]; ok {
					pb.Target = prevBk.Target
					pb.MatchedShelfID = sb.ID
					pb.MatchedName = sb.Name
					if prevBk.MatchType != "" && prevBk.MatchType != "standalone" {
						pb.MatchType = prevBk.MatchType
					} else {
						pb.MatchType = "manual"
					}
					if sv, ok := shelfViewByID[sb.ID]; ok {
						pb.MatchedBaseSec = sv.MergedSec
					}
					appliedPrev = true
					preservedBindings++
				}
			}
		}
		if !appliedPrev {
			mt, matched := autoMatchShelfBookForImport(bk.Title, bk.Author, shelf)
			pb.MatchType = mt
			if matched != nil {
				pb.Target = "shelf:" + matched.ID
				pb.MatchedShelfID = matched.ID
				pb.MatchedName = matched.Name
				if sv, ok := shelfViewByID[matched.ID]; ok {
					pb.MatchedBaseSec = sv.MergedSec
				}
			}
		}
		previewBooks = append(previewBooks, pb)
	}

	return map[string]any{
		"ok":                true,
		"data":              payload,
		"books":             previewBooks,
		"shelfBooks":        shelfViews,
		"activeDays":        countPositiveDays(payload.Daily),
		"isReimport":        prevSrc != nil,
		"preservedBindings": preservedBindings,
	}
}

func (a *App) handleReadingImportApply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	body, err := io.ReadAll(io.LimitReader(r.Body, maxImportBodyBytes+1))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "读取请求失败")
		return
	}
	if len(body) > maxImportBodyBytes {
		writeJSONError(w, http.StatusRequestEntityTooLarge, "导入数据过大（超过 4 MB 上限）")
		return
	}

	var req struct {
		Data         *ReadingImportPayload     `json:"data"`
		IncludeExtra bool                      `json:"includeExtra"`
		CutoffDate   string                    `json:"cutoffDate"`
		Bindings     []ReadingImportBindingReq `json:"bindings"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.Data == nil {
		writeJSONError(w, http.StatusBadRequest, "无效的导入请求参数")
		return
	}

	payload, err := ValidateReadingImportPayload(*req.Data)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	cutoffYMD, cutoffISO, err := formatCutoffYYYYMMDD(req.CutoffDate)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	filteredDaily := make(map[string]int64, len(payload.Daily))
	var sumDaily int64
	for d, sec := range payload.Daily {
		if cutoffYMD != "" && d >= cutoffYMD {
			continue
		}
		if sec > 0 {
			filteredDaily[d] = sec
			sumDaily += sec
		}
	}
	var appliedExtra int64
	if req.IncludeExtra {
		appliedExtra = payload.ExtraTotalSec
	}
	appliedTotal := sumDaily + appliedExtra

	bindingMap := make(map[string]string, len(req.Bindings))
	for _, b := range req.Bindings {
		if id := strings.TrimSpace(b.SourceBookID); id != "" {
			bindingMap[id] = strings.TrimSpace(b.Target)
		}
	}

	a.readingMu.Lock()
	defer a.readingMu.Unlock()

	now := time.Now()
	ledger, _, err := a.ingestLocalReadingTimeLocked(now)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("读取当前阅读记录失败: %v", err))
		return
	}

	shelf := ReadLegadoShelf(a.root)
	shelfByID := make(map[string]ShelfBook, len(shelf))
	for _, sb := range shelf {
		shelfByID[sb.ID] = sb
	}

	extBooks := make([]ExternalReadingBook, 0, len(payload.Books))
	activeBooks := 0
	for _, bk := range payload.Books {
		target, hasExplicit := bindingMap[bk.SourceBookID]
		if !hasExplicit || target == "" {
			for _, mid := range bk.MergedSourceBookIDs {
				if t, ok := bindingMap[mid]; ok && t != "" {
					target = t
					hasExplicit = true
					break
				}
			}
		}
		var matchType string
		if !hasExplicit || target == "" {
			mt, matched := autoMatchShelfBookForImport(bk.Title, bk.Author, shelf)
			matchType = mt
			if matched != nil {
				target = "shelf:" + matched.ID
			} else {
				target = "standalone"
			}
		} else if target == "skip" {
			matchType = "skip"
		} else if target == "standalone" {
			matchType = "standalone"
		} else if strings.HasPrefix(target, "shelf:") {
			sid := strings.TrimPrefix(target, "shelf:")
			sb, ok := shelfByID[sid]
			if !ok {
				writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("绑定的书架书籍 %q 不存在，请刷新后重试", sid))
				return
			}
			if strings.TrimSpace(sb.Name) == strings.TrimSpace(bk.Title) {
				matchType = "exact"
			} else {
				matchType = "manual"
			}
		} else {
			writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("无效的绑定目标 %q", target))
			return
		}

		var canon string
		if strings.HasPrefix(target, "shelf:") {
			canon = shelfBookCanonKey(shelfByID[strings.TrimPrefix(target, "shelf:")])
		} else if target == "standalone" {
			canon = extBookCanonKey(payload.SourceID, bk.SourceBookID)
		}
		if target != "skip" {
			activeBooks++
		}
		edCount := bk.EditionCount
		if edCount <= 1 {
			edCount = 0
		}
		bookTotalSec := bk.TotalSec
		var bookDaily map[string]int64
		if len(bk.Daily) > 0 {
			origDailySum := sumDailyMap(bk.Daily)
			origExtra := bk.TotalSec - origDailySum
			if origExtra < 0 {
				origExtra = 0
			}
			bookDaily = make(map[string]int64, len(bk.Daily))
			var keptDailySum int64
			for d, sec := range bk.Daily {
				if sec <= 0 || (cutoffYMD != "" && d >= cutoffYMD) {
					continue
				}
				bookDaily[d] = sec
				keptDailySum += sec
			}
			if len(bookDaily) == 0 {
				bookDaily = nil
			}
			bookTotalSec = keptDailySum
			if req.IncludeExtra {
				bookTotalSec += origExtra
			}
		}
		var bookYearly map[string]int64
		if len(bk.Yearly) > 0 {
			cutoffYear := ""
			if len(cutoffYMD) >= 4 {
				cutoffYear = cutoffYMD[:4]
			}
			bookYearly = make(map[string]int64, len(bk.Yearly))
			for yr, sec := range bk.Yearly {
				if sec <= 0 || !isFourDigitYear(yr) {
					continue
				}
				if cutoffYear != "" && yr > cutoffYear {
					continue
				}
				bookYearly[yr] = sec
			}
			if len(bookYearly) == 0 {
				bookYearly = nil
			}
		}
		extBooks = append(extBooks, ExternalReadingBook{
			SourceBookID:        bk.SourceBookID,
			Title:               bk.Title,
			Author:              bk.Author,
			TotalSec:            bookTotalSec,
			Daily:               bookDaily,
			Yearly:              bookYearly,
			Target:              target,
			CanonKey:            canon,
			MatchType:           matchType,
			EditionCount:        edCount,
			MergedSourceBookIDs: bk.MergedSourceBookIDs,
		})
	}

	if appliedTotal == 0 && activeBooks == 0 {
		writeJSONError(w, http.StatusBadRequest, "应用当前筛选条件后没有可导入的数据")
		return
	}

	beforeStats := ReadLegadoReadingStats(a.root, now)
	summary := fmt.Sprintf("导入「%s」前备份（原总计 %s）", payload.SourceName, formatReadingImportActionDur(beforeStats.TotalSec))
	snapMeta, err := a.createReadingImportSnapshotLocked("apply", payload.SourceID, payload.SourceName, summary, now)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	store := loadExternalReadingStore(a.root)
	src := &ExternalReadingSource{
		SourceID:             payload.SourceID,
		SourceName:           payload.SourceName,
		ImportedAtUnix:       now.Unix(),
		ExportedAt:           payload.ExportedAt,
		IncludeExtra:         req.IncludeExtra,
		CutoffDate:           cutoffISO,
		RawExtraTotalSec:     payload.ExtraTotalSec,
		AppliedExtraTotalSec: appliedExtra,
		Daily:                filteredDaily,
		TotalSec:             appliedTotal,
		Books:                extBooks,
	}
	store.Sources[src.SourceID] = src
	ledger.Devices[extDeviceID(src.SourceID)] = buildExternalDeviceContrib(src, shelfByID)
	ledger.Revision++

	flushed, err := a.commitExternalImportStateLocked(&ledger, store, now)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.notifyReceiptWatch()
	a.notifySyncLifecycle()

	status := a.buildReadingImportStatusLocked(ledger)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"sourceId":     src.SourceID,
		"sourceName":   src.SourceName,
		"importedSec":  src.TotalSec,
		"flushed":      flushed,
		"pendingFlush": ledger.PendingFlush,
		"backup":       snapMeta,
		"status":       status,
	})
}

func (a *App) handleReadingImportRematch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		SourceID string                    `json:"sourceId"`
		Bindings []ReadingImportBindingReq `json:"bindings"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的书籍关联请求")
		return
	}
	sourceID := strings.ToLower(strings.TrimSpace(req.SourceID))
	if sourceID == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少 sourceId")
		return
	}

	a.readingMu.Lock()
	defer a.readingMu.Unlock()

	now := time.Now()
	ledger, _, err := a.ingestLocalReadingTimeLocked(now)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("读取当前阅读记录失败: %v", err))
		return
	}

	store := loadExternalReadingStore(a.root)
	src, ok := store.Sources[sourceID]
	if !ok || src == nil {
		writeJSONError(w, http.StatusNotFound, "未找到对应的外部导入来源")
		return
	}

	shelf := ReadLegadoShelf(a.root)
	shelfByID := make(map[string]ShelfBook, len(shelf))
	for _, sb := range shelf {
		shelfByID[sb.ID] = sb
	}

	bindingMap := make(map[string]string, len(req.Bindings))
	for _, b := range req.Bindings {
		if id := strings.TrimSpace(b.SourceBookID); id != "" {
			bindingMap[id] = strings.TrimSpace(b.Target)
		}
	}

	updatedBooks := make([]ExternalReadingBook, len(src.Books))
	copy(updatedBooks, src.Books)
	changedCount := 0

	for i := range updatedBooks {
		bk := &updatedBooks[i]
		nextTarget, ok := bindingMap[bk.SourceBookID]
		if !ok || nextTarget == "" || nextTarget == bk.Target {
			continue
		}
		switch {
		case nextTarget == "standalone":
			bk.Target = "standalone"
			bk.CanonKey = extBookCanonKey(src.SourceID, bk.SourceBookID)
			bk.MatchType = "standalone"
		case nextTarget == "skip":
			bk.Target = "skip"
			bk.CanonKey = ""
			bk.MatchType = "skip"
		case strings.HasPrefix(nextTarget, "shelf:"):
			sid := strings.TrimPrefix(nextTarget, "shelf:")
			sb, exists := shelfByID[sid]
			if !exists {
				writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("绑定的书架书籍 %q 不存在", sid))
				return
			}
			bk.Target = nextTarget
			bk.CanonKey = shelfBookCanonKey(sb)
			if strings.TrimSpace(sb.Name) == strings.TrimSpace(bk.Title) {
				bk.MatchType = "exact"
			} else {
				bk.MatchType = "manual"
			}
		default:
			writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("无效的绑定目标 %q", nextTarget))
			return
		}
		changedCount++
	}

	if changedCount == 0 {
		status := a.buildReadingImportStatusLocked(ledger)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"changedCount": 0,
			"flushed":      false,
			"pendingFlush": ledger.PendingFlush,
			"status":       status,
		})
		return
	}

	beforeStats := ReadLegadoReadingStats(a.root, now)
	summary := fmt.Sprintf("重新匹配「%s」书籍前备份（%d 本变更，原总计 %s）", src.SourceName, changedCount, formatReadingImportActionDur(beforeStats.TotalSec))
	snapMeta, err := a.createReadingImportSnapshotLocked("rematch", src.SourceID, src.SourceName, summary, now)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	src.Books = updatedBooks
	ledger.Devices[extDeviceID(src.SourceID)] = buildExternalDeviceContrib(src, shelfByID)
	ledger.Revision++

	flushed, err := a.commitExternalImportStateLocked(&ledger, store, now)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	status := a.buildReadingImportStatusLocked(ledger)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"changedCount": changedCount,
		"flushed":      flushed,
		"pendingFlush": ledger.PendingFlush,
		"backup":       snapMeta,
		"status":       status,
	})
}

func (a *App) handleReadingImportRemove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		SourceID string `json:"sourceId"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效请求")
		return
	}
	sourceID := strings.ToLower(strings.TrimSpace(req.SourceID))
	if sourceID == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少 sourceId")
		return
	}

	a.readingMu.Lock()
	defer a.readingMu.Unlock()

	now := time.Now()
	ledger, _, err := a.ingestLocalReadingTimeLocked(now)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("读取当前阅读记录失败: %v", err))
		return
	}

	store := loadExternalReadingStore(a.root)
	src := store.Sources[sourceID]
	devKey := extDeviceID(sourceID)
	if src == nil && ledger.Devices[devKey] == nil {
		writeJSONError(w, http.StatusNotFound, "未找到对应的外部导入来源")
		return
	}
	sourceName := sourceID
	if src != nil && src.SourceName != "" {
		sourceName = src.SourceName
	}

	beforeStats := ReadLegadoReadingStats(a.root, now)
	summary := fmt.Sprintf("移除「%s」前备份（原总计 %s）", sourceName, formatReadingImportActionDur(beforeStats.TotalSec))
	snapMeta, err := a.createReadingImportSnapshotLocked("remove", sourceID, sourceName, summary, now)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	delete(store.Sources, sourceID)
	delete(ledger.Devices, devKey)
	ledger.Revision++

	flushed, err := a.commitExternalImportStateLocked(&ledger, store, now)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.notifyReceiptWatch()

	status := a.buildReadingImportStatusLocked(ledger)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"sourceId":     sourceID,
		"sourceName":   sourceName,
		"flushed":      flushed,
		"pendingFlush": ledger.PendingFlush,
		"backup":       snapMeta,
		"status":       status,
	})
}

func (a *App) handleReadingImportRollback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		BackupID string `json:"backupId"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效请求")
		return
	}
	backupID := strings.TrimSpace(req.BackupID)
	if !reImportBackupID.MatchString(backupID) {
		writeJSONError(w, http.StatusBadRequest, "无效的备份 ID")
		return
	}

	a.readingMu.Lock()
	defer a.readingMu.Unlock()

	if isLegadoRunningFn() {
		writeJSONError(w, http.StatusConflict, errRollbackLegadoRunning.Error())
		return
	}

	snapDir := filepath.Join(readingImportBackupsDir(a.root), backupID)
	metaBytes, err := os.ReadFile(filepath.Join(snapDir, "meta.json"))
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "未找到指定的备份快照")
		return
	}
	var meta ReadingImportBackupMeta
	if err := json.Unmarshal(metaBytes, &meta); err != nil || meta.ID == "" {
		writeJSONError(w, http.StatusInternalServerError, "备份快照元数据损坏")
		return
	}

	var v2Bak, ledgerBak, importsBak []byte
	if meta.HadReadingTimeV2 {
		v2Bak, err = os.ReadFile(filepath.Join(snapDir, "reading-time-v2.bak"))
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "备份快照缺少 reading-time-v2.bak")
			return
		}
		if _, ok := ParseReadingTimeV2Full(v2Bak); !ok {
			writeJSONError(w, http.StatusInternalServerError, "备份快照中的 reading-time-v2 校验失败")
			return
		}
	}
	if meta.HadLedger {
		ledgerBak, err = os.ReadFile(filepath.Join(snapDir, "reading-ledger.json.bak"))
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "备份快照缺少 reading-ledger.json.bak")
			return
		}
		var tmpLedger ReadingLedger
		if json.Unmarshal(bytes.TrimPrefix(ledgerBak, []byte{0xEF, 0xBB, 0xBF}), &tmpLedger) != nil {
			writeJSONError(w, http.StatusInternalServerError, "备份快照中的 reading-ledger.json 格式损坏")
			return
		}
	}
	if meta.HadImports {
		importsBak, err = os.ReadFile(filepath.Join(snapDir, "reading-imports.json.bak"))
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "备份快照缺少 reading-imports.json.bak")
			return
		}
		var tmpStore ExternalReadingStore
		if json.Unmarshal(bytes.TrimPrefix(importsBak, []byte{0xEF, 0xBB, 0xBF}), &tmpStore) != nil {
			writeJSONError(w, http.StatusInternalServerError, "备份快照中的 reading-imports.json 格式损坏")
			return
		}
	}

	now := time.Now()
	curStats := ReadLegadoReadingStats(a.root, now)
	preSummary := fmt.Sprintf("回滚至 %s 前自动保护快照（当前总计 %s）", meta.ID, formatReadingImportActionDur(curStats.TotalSec))
	if _, err := a.createReadingImportSnapshotLocked("rollback", meta.SourceID, meta.SourceName, preSummary, now); err != nil {
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("创建回滚前保护快照失败: %v", err))
		return
	}

	v2Path := filepath.Join(a.root, "kindle-legado", "data", "source-state", "reading-time-v2")
	lPath := readingLedgerPath(a.root)
	iPath := readingImportsPath(a.root)

	if meta.HadReadingTimeV2 {
		if err := writeBytesAtomic(v2Path, v2Bak, 0o644); err != nil {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("还原 reading-time-v2 失败: %v", err))
			return
		}
	} else {
		_ = os.Remove(v2Path)
	}

	if meta.HadLedger {
		if err := writeBytesAtomic(lPath, ledgerBak, 0o644); err != nil {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("还原 reading-ledger.json 失败: %v", err))
			return
		}
	} else {
		_ = os.Remove(lPath)
	}

	if meta.HadImports {
		if err := writeBytesAtomic(iPath, importsBak, 0o644); err != nil {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("还原 reading-imports.json 失败: %v", err))
			return
		}
	} else {
		_ = os.Remove(iPath)
	}

	a.invalidateStatusCache()
	a.notifyReceiptWatch()
	restoredLedger := loadReadingLedger(a.root)
	status := a.buildReadingImportStatusLocked(restoredLedger)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"backupId": meta.ID,
		"status":   status,
	})
}

func (a *App) handleReadingImportDeleteBackup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	a.touchActivity()

	var req struct {
		BackupID string `json:"backupId"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效请求")
		return
	}
	backupID := strings.TrimSpace(req.BackupID)
	if !reImportBackupID.MatchString(backupID) {
		writeJSONError(w, http.StatusBadRequest, "无效的备份 ID")
		return
	}

	a.readingMu.Lock()
	defer a.readingMu.Unlock()

	snapDir := filepath.Join(readingImportBackupsDir(a.root), backupID)
	if !dirExists(snapDir) {
		writeJSONError(w, http.StatusNotFound, "未找到指定的备份快照")
		return
	}
	if err := os.RemoveAll(snapDir); err != nil {
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("删除快照失败: %v", err))
		return
	}

	status := a.buildReadingImportStatusLocked(loadReadingLedger(a.root))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"backupId": backupID,
		"status":   status,
	})
}

func (a *App) buildReadingExportPayloadLocked(now time.Time) (*ReadingImportPayload, error) {
	ledger, _, err := a.ingestLocalReadingTimeLocked(now)
	if err != nil {
		return nil, fmt.Errorf("读取当前阅读记录失败: %w", err)
	}
	var mergedDoc RawReadingV2
	var bookYearExtraByID map[string]map[string]int64
	if hasLegadoNativeReadingStatsSync(a.root) {
		if doc, extras, ok := a.buildCombinedDiskWithExternalLedger(now, ledger); ok {
			mergedDoc = doc
			bookYearExtraByID = extras
		} else {
			mergedDoc, bookYearExtraByID = a.buildMergedReadingV2WithYearExtras(ledger)
		}
	} else {
		mergedDoc, bookYearExtraByID = a.buildMergedReadingV2WithYearExtras(ledger)
	}

	shelf := ReadLegadoShelf(a.root)
	shelfByID := make(map[string]ShelfBook, len(shelf))
	for _, sb := range shelf {
		shelfByID[sb.ID] = sb
	}

	extStore := loadExternalReadingStore(a.root)
	authorByLastID := make(map[string]string)
	authorByTitle := make(map[string]string)
	for _, src := range extStore.Sources {
		if src == nil {
			continue
		}
		for _, bk := range src.Books {
			if bk.Author == "" {
				continue
			}
			lid := extBookLastID(src.SourceID, bk.SourceBookID)
			if authorByLastID[lid] == "" {
				authorByLastID[lid] = bk.Author
			}
			if tKey := strings.TrimSpace(bk.Title); tKey != "" && authorByTitle[tKey] == "" {
				authorByTitle[tKey] = bk.Author
			}
		}
	}

	cleanDaily := make(map[string]int64, len(mergedDoc.Daily))
	var sumDaily int64
	for d, sec := range mergedDoc.Daily {
		if sec <= 0 || !isEightDigits(d) {
			continue
		}
		if sec > maxDailySecLimit {
			sec = maxDailySecLimit
		}
		cleanDaily[d] = sec
		sumDaily += sec
	}

	totalSec := mergedDoc.TotalSec
	if totalSec < sumDaily {
		totalSec = sumDaily
	}
	extraTotalSec := totalSec - sumDaily

	books := make([]ReadingImportBookInput, 0, len(mergedDoc.Books))
	for id, bk := range mergedDoc.Books {
		if bk == nil {
			continue
		}
		title := strings.TrimSpace(bk.Name)
		author := ""
		if sb, ok := shelfByID[id]; ok {
			if strings.TrimSpace(sb.Name) != "" {
				title = strings.TrimSpace(sb.Name)
			}
			author = sb.Author
		}
		if title == "" {
			title = id
		}
		if author == "" {
			author = authorByLastID[id]
		}
		if author == "" {
			author = authorByTitle[title]
		}

		var bkDaily map[string]int64
		var bkDailySum int64
		if len(bk.Daily) > 0 {
			bkDaily = make(map[string]int64, len(bk.Daily))
			for d, sec := range bk.Daily {
				if sec <= 0 || !isEightDigits(d) {
					continue
				}
				if sec > maxDailySecLimit {
					sec = maxDailySecLimit
				}
				bkDaily[d] = sec
				bkDailySum += sec
			}
			if len(bkDaily) == 0 {
				bkDaily = nil
			}
		}

		bkTotal := bk.TotalSec
		if bkTotal < bkDailySum {
			bkTotal = bkDailySum
		}
		if bkTotal <= 0 {
			continue
		}

		sbID := sanitizeImportText(id, 80)
		if sbID == "" {
			sbID = "lb_" + stableBookHash12(id, title)
		}

		var bkYearly map[string]int64
		if extraByYr := bookYearExtraByID[id]; len(extraByYr) > 0 {
			bkYearly = make(map[string]int64, len(extraByYr))
			for d, sec := range bkDaily {
				if sec > 0 && isEightDigits(d) {
					bkYearly[d[:4]] += sec
				}
			}
			for yr, sec := range extraByYr {
				if sec > 0 && isFourDigitYear(yr) {
					bkYearly[yr] += sec
				}
			}
			if len(bkYearly) == 0 {
				bkYearly = nil
			}
		}
		if bkYearlySum := sumYearlyMap(bkYearly); bkTotal < bkYearlySum {
			bkTotal = bkYearlySum
		}

		books = append(books, ReadingImportBookInput{
			SourceBookID: sbID,
			Title:        title,
			Author:       author,
			TotalSec:     bkTotal,
			Daily:        bkDaily,
			Yearly:       bkYearly,
		})
	}

	sort.Slice(books, func(i, j int) bool {
		if books[i].TotalSec != books[j].TotalSec {
			return books[i].TotalSec > books[j].TotalSec
		}
		if books[i].Title != books[j].Title {
			return books[i].Title < books[j].Title
		}
		return books[i].SourceBookID < books[j].SourceBookID
	})
	if len(books) > maxImportBooks {
		books = books[:maxImportBooks]
	}

	if totalSec == 0 && len(books) == 0 {
		return nil, errors.New("暂无可导出的阅读记录")
	}

	return ValidateReadingImportPayload(ReadingImportPayload{
		Schema:        readingImportSchemaV1,
		SourceID:      "legadobox-backup",
		SourceName:    "LegadoBox 备份",
		ExportedAt:    now.Format(time.RFC3339),
		TotalSec:      totalSec,
		ExtraTotalSec: extraTotalSec,
		Daily:         cleanDaily,
		Books:         books,
	})
}

func (a *App) handleReadingImportExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	a.touchActivity()

	now := time.Now()
	a.readingMu.Lock()
	payload, err := a.buildReadingExportPayloadLocked(now)
	a.readingMu.Unlock()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	out, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("序列化导出数据失败: %v", err))
		return
	}
	out = append(out, '\n')

	filename := fmt.Sprintf("legadobox-reading-%s.json", now.Format("20060102"))
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(out)
}
