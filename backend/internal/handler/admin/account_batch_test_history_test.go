package admin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func setupBatchTestHistoryRouter(t *testing.T) (*gin.Engine, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	dir := t.TempDir()
	h := NewAccountHandler(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	h.SetBatchTestHistoryDir(dir)

	r := gin.New()
	r.GET("/history", h.ListBatchTestHistory)
	r.PUT("/history/:runId", h.SaveBatchTestHistory)
	r.GET("/history/:runId/items/:accountId/html", h.GetBatchTestHistoryItemHTML)
	r.DELETE("/history/:runId", h.DeleteBatchTestHistory)
	return r, dir
}

func TestBatchTestHistorySavesLocalHTMLAndRetainsLatestFiveRuns(t *testing.T) {
	r, dir := setupBatchTestHistoryRouter(t)

	for i := 1; i <= 7; i++ {
		runID := fmt.Sprintf("run_000%d", i)
		payload := map[string]any{
			"test_type": "pelican_svg",
			"test_name": "鹈鹕测试",
			"prompt":    "帮我生成html，内容是svg绘制鹈鹕骑自行车2D动画",
			"items": []map[string]any{
				{
					"account_id":      100 + i,
					"account_name":    fmt.Sprintf("acc-%d", i),
					"platform":        "anthropic",
					"account_type":    "apikey",
					"requested_model": "claude-sonnet-4-6",
					"actual_model":    "claude-sonnet-4-6",
					"status":          "success",
					"duration_ms":     1200 + i,
					"html":            fmt.Sprintf("<!doctype html><html><body><svg id=\"run-%d\"></svg></body></html>", i),
				},
			},
		}
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPut, "/history/"+runID, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		// Ensure distinct created_at ordering between runs.
		time.Sleep(5 * time.Millisecond)
	}

	// Verify only latest 5 runs exist on disk and in list API.
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/history", nil))
	require.Equal(t, http.StatusOK, w.Code)

	var listResp struct {
		Code int `json:"code"`
		Data struct {
			Runs []AccountBatchTestHistoryRun `json:"runs"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &listResp))
	require.Len(t, listResp.Data.Runs, 5)
	require.Equal(t, "run_0007", listResp.Data.Runs[0].ID)
	require.Equal(t, "run_0003", listResp.Data.Runs[4].ID)
	require.Empty(t, listResp.Data.Runs[0].Items[0].HTML, "run.json should not inline HTML")
	require.True(t, listResp.Data.Runs[0].Items[0].HasHTML)

	// Older run directories must have been pruned from disk.
	_, err := os.Stat(filepath.Join(dir, "run_0001"))
	require.True(t, os.IsNotExist(err))
	_, err = os.Stat(filepath.Join(dir, "run_0002"))
	require.True(t, os.IsNotExist(err))

	// Local .html file must exist and be readable via the item HTML endpoint.
	localHTMLPath := filepath.Join(dir, "run_0007", "account-107.html")
	diskHTML, err := os.ReadFile(localHTMLPath)
	require.NoError(t, err)
	require.Contains(t, string(diskHTML), `id="run-7"`)

	wHTML := httptest.NewRecorder()
	r.ServeHTTP(wHTML, httptest.NewRequest(http.MethodGet, "/history/run_0007/items/107/html", nil))
	require.Equal(t, http.StatusOK, wHTML.Code)
	require.Contains(t, wHTML.Body.String(), `id=\"run-7\"`)

	// Delete removes directory.
	wDel := httptest.NewRecorder()
	r.ServeHTTP(wDel, httptest.NewRequest(http.MethodDelete, "/history/run_0007", nil))
	require.Equal(t, http.StatusOK, wDel.Code)
	_, err = os.Stat(filepath.Join(dir, "run_0007"))
	require.True(t, os.IsNotExist(err))
}

func TestBatchTestHistoryRejectsInvalidRunID(t *testing.T) {
	r, _ := setupBatchTestHistoryRouter(t)

	for _, badID := range []string{"bad..id", "ab", "run$evil"} {
		req := httptest.NewRequest(http.MethodPut, "/history/"+badID, bytes.NewReader([]byte(`{"items":[]}`)))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, http.StatusBadRequest, w.Code, "runID=%s", badID)
	}
}
