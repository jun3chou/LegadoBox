package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	zlibCommentLimit    = 50
	zlibMaxCommentBytes = 512 << 10
)

// Keep the public response independent of profiles, reactions and account data.
type zlibComment struct {
	ID       string `json:"id"`
	ParentID string `json:"parentId,omitempty"`
	Name     string `json:"name,omitempty"`
	Date     string `json:"date,omitempty"`
	Text     string `json:"text"`
}

type zlibCommentPage struct {
	Comments   []zlibComment `json:"comments"`
	NextOffset int           `json:"nextOffset,omitempty"`
}

func parseZLibComments(body []byte, bookID string, offset int) (zlibCommentPage, error) {
	var result struct {
		Success  int  `json:"success"`
		Disabled bool `json:"commentsDisabled"`
		Comments []struct {
			ID       json.Number `json:"id"`
			ParentID json.Number `json:"parent_id"`
			Object   string      `json:"object"`
			BookID   json.Number `json:"object_id"`
			Date     string      `json:"date"`
			Text     string      `json:"text"`
			User     struct {
				Name string `json:"name"`
			} `json:"user"`
		} `json:"comments"`
	}
	var page zlibCommentPage
	if err := json.Unmarshal(body, &result); err != nil || result.Success != 1 || result.Comments == nil {
		return page, errors.New("评论数据异常")
	}
	if result.Disabled && len(result.Comments) == 0 {
		return page, errors.New("此书已关闭评论")
	}
	page.Comments = make([]zlibComment, 0, len(result.Comments))
	for _, row := range result.Comments {
		if row.Object != "book" || row.BookID.String() != bookID || row.ID == "" {
			return zlibCommentPage{}, errors.New("评论与书籍不匹配")
		}
		text := strings.TrimSpace(html.UnescapeString(zlibHTMLBreakRe.ReplaceAllString(row.Text, "\n")))
		if text == "" {
			continue
		}
		date, _, _ := strings.Cut(row.Date, " ")
		page.Comments = append(page.Comments, zlibComment{
			ID: row.ID.String(), ParentID: row.ParentID.String(),
			Name: strings.TrimSpace(html.UnescapeString(row.User.Name)), Date: date, Text: text,
		})
	}
	// Some mirrors return more than the requested limit. Offset counts raw
	// records including replies, not just the visible top-level threads.
	if len(result.Comments) >= zlibCommentLimit {
		page.NextOffset = offset + len(result.Comments)
	}
	return page, nil
}

func fetchZLibComments(ctx context.Context, cfg ZLibConfig, bookID string, offset int) (zlibCommentPage, error) {
	path := fmt.Sprintf("/papi/comments/book/%s/%d?limit=%d", bookID, offset, zlibCommentLimit)
	lastErr := errors.New("评论暂时无法加载")
	for _, domain := range orderedZLibDomains(cfg) {
		if ctx.Err() != nil {
			return zlibCommentPage{}, ctx.Err()
		}
		// The website's comments endpoint is public. Never forward login cookies.
		body, err := zlibJSONRequest(ctx, cfg.ProxyURL, domain, http.MethodGet, path, nil, "", "", zlibMaxCommentBytes)
		if err != nil {
			var failover *zlibFailoverError
			if errors.As(err, &failover) && failover.CanFailover {
				continue
			}
			break
		}
		page, err := parseZLibComments(body, bookID, offset)
		if err == nil {
			return page, nil
		}
		lastErr = err
	}
	return zlibCommentPage{}, lastErr
}

func (a *App) handleZLibComments(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "请求方法不支持")
		return
	}
	var req struct {
		ID     string `json:"id"`
		Offset int    `json:"offset"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求参数无效")
		return
	}
	id, err := strconv.ParseUint(req.ID, 10, 64)
	if err != nil || id == 0 || req.Offset < 0 || req.Offset > 1000000 {
		writeJSONError(w, http.StatusBadRequest, "书籍标识或评论位置无效")
		return
	}
	cfg := a.getZLibConfig()
	if len(cfg.Domains) == 0 || cfg.RemixUserID == "" || cfg.RemixUserKey == "" {
		writeJSONError(w, http.StatusBadRequest, "请先配置并登录 Z-Library")
		return
	}
	a.touchActivity()
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	page, err := fetchZLibComments(ctx, cfg, strconv.FormatUint(id, 10), req.Offset)
	if err != nil {
		if ctx.Err() != nil {
			writeJSONError(w, http.StatusGatewayTimeout, "评论加载超时")
			return
		}
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "comments": page.Comments, "nextOffset": page.NextOffset})
}
