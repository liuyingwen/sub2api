package admin

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/setup"
	"github.com/gin-gonic/gin"
)

const (
	maxAccountBatchTestHistoryRuns  = 5
	maxAccountBatchTestHistoryItems = 500
	maxAccountBatchTestHTMLBytes    = 2 << 20   // 2 MiB per HTML artifact
	maxAccountBatchTestRawBytes     = 256 << 10 // 256 KiB per raw text output
	accountBatchTestDirName         = "account-batch-tests"
)

var validBatchTestRunIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{4,64}$`)

// AccountBatchTestRunSummary holds aggregate counters for a batch test run.
type AccountBatchTestRunSummary struct {
	Total      int `json:"total"`
	Success    int `json:"success"`
	WithHTML   int `json:"with_html"`
	Failed     int `json:"failed"`
	Incomplete int `json:"incomplete"`
}

// AccountBatchTestHistoryItem records one account's outcome in a batch test run.
// HTML payloads are stored as standalone .html files in the run directory rather
// than inline inside run.json.
type AccountBatchTestHistoryItem struct {
	AccountID      int64  `json:"account_id"`
	AccountName    string `json:"account_name"`
	Platform       string `json:"platform"`
	AccountType    string `json:"account_type"`
	RequestedModel string `json:"requested_model"`
	ActualModel    string `json:"actual_model"`
	Status         string `json:"status"`
	DurationMs     int64  `json:"duration_ms"`
	Error          string `json:"error,omitempty"`
	HasHTML        bool   `json:"has_html"`
	HTMLSize       int    `json:"html_size,omitempty"`
	RawOutput      string `json:"raw_output,omitempty"`
	// Write-only payload when saving; stripped before persisting run.json.
	HTML string `json:"html,omitempty"`
}

// AccountBatchTestHistoryRun represents one persisted batch test run.
type AccountBatchTestHistoryRun struct {
	ID              string                        `json:"id"`
	TestType        string                        `json:"test_type"`
	TestName        string                        `json:"test_name"`
	Prompt          string                        `json:"prompt"`
	ReasoningEffort string                        `json:"reasoning_effort,omitempty"`
	CreatedAt       time.Time                     `json:"created_at"`
	UpdatedAt       time.Time                     `json:"updated_at"`
	Summary         AccountBatchTestRunSummary    `json:"summary"`
	Items           []AccountBatchTestHistoryItem `json:"items"`
}

type saveAccountBatchTestHistoryRequest struct {
	TestType        string                        `json:"test_type"`
	TestName        string                        `json:"test_name"`
	Prompt          string                        `json:"prompt"`
	ReasoningEffort string                        `json:"reasoning_effort"`
	Items           []AccountBatchTestHistoryItem `json:"items"`
}

// SetBatchTestHistoryDir overrides the local directory used to store batch test
// history and HTML outputs (intended for tests).
func (h *AccountHandler) SetBatchTestHistoryDir(dir string) {
	if h == nil {
		return
	}
	h.batchTestHistoryDir = strings.TrimSpace(dir)
}

func (h *AccountHandler) resolveBatchTestHistoryDir() string {
	if h != nil && strings.TrimSpace(h.batchTestHistoryDir) != "" {
		return filepath.Clean(h.batchTestHistoryDir)
	}
	return filepath.Join(setup.GetDataDir(), accountBatchTestDirName)
}

func isValidBatchTestRunID(runID string) bool {
	return validBatchTestRunIDPattern.MatchString(runID)
}

func batchTestHTMLFilePath(runDir string, accountID int64) string {
	return filepath.Join(runDir, fmt.Sprintf("account-%d.html", accountID))
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func summarizeBatchTestItems(items []AccountBatchTestHistoryItem) AccountBatchTestRunSummary {
	summary := AccountBatchTestRunSummary{Total: len(items)}
	for _, item := range items {
		if item.HasHTML {
			summary.WithHTML++
		}
		switch item.Status {
		case "success", "no_html":
			summary.Success++
		case "error":
			summary.Failed++
		default:
			summary.Incomplete++
		}
	}
	return summary
}

func readBatchTestRunMeta(runDir string) (*AccountBatchTestHistoryRun, error) {
	data, err := os.ReadFile(filepath.Join(runDir, "run.json"))
	if err != nil {
		return nil, err
	}
	var run AccountBatchTestHistoryRun
	if err := json.Unmarshal(data, &run); err != nil {
		return nil, err
	}
	return &run, nil
}

func listBatchTestRunsLocked(baseDir string) ([]*AccountBatchTestHistoryRun, error) {
	entries, err := os.ReadDir(baseDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []*AccountBatchTestHistoryRun{}, nil
		}
		return nil, err
	}
	runs := make([]*AccountBatchTestHistoryRun, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || !isValidBatchTestRunID(entry.Name()) {
			continue
		}
		run, readErr := readBatchTestRunMeta(filepath.Join(baseDir, entry.Name()))
		if readErr != nil || run == nil {
			continue
		}
		runs = append(runs, run)
	}
	sort.Slice(runs, func(i, j int) bool {
		if !runs[i].CreatedAt.Equal(runs[j].CreatedAt) {
			return runs[i].CreatedAt.After(runs[j].CreatedAt)
		}
		return runs[i].ID > runs[j].ID
	})
	return runs, nil
}

func pruneBatchTestHistoryLocked(baseDir string, keep int) error {
	entries, err := os.ReadDir(baseDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	type dirRecord struct {
		name      string
		createdAt time.Time
	}
	records := make([]dirRecord, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || !isValidBatchTestRunID(entry.Name()) {
			continue
		}
		runDir := filepath.Join(baseDir, entry.Name())
		ts := time.Time{}
		if run, readErr := readBatchTestRunMeta(runDir); readErr == nil && run != nil {
			ts = run.CreatedAt
		} else if info, statErr := entry.Info(); statErr == nil {
			ts = info.ModTime()
		}
		records = append(records, dirRecord{name: entry.Name(), createdAt: ts})
	}
	if len(records) <= keep {
		return nil
	}
	sort.Slice(records, func(i, j int) bool {
		if !records[i].createdAt.Equal(records[j].createdAt) {
			return records[i].createdAt.After(records[j].createdAt)
		}
		return records[i].name > records[j].name
	})
	for _, stale := range records[keep:] {
		_ = os.RemoveAll(filepath.Join(baseDir, stale.name))
	}
	return nil
}

// ListBatchTestHistory returns the most recent 5 persisted batch test runs.
// GET /api/v1/admin/accounts/batch-tests/history
func (h *AccountHandler) ListBatchTestHistory(c *gin.Context) {
	baseDir := h.resolveBatchTestHistoryDir()
	h.batchTestHistoryMu.Lock()
	runs, err := listBatchTestRunsLocked(baseDir)
	h.batchTestHistoryMu.Unlock()
	if err != nil {
		response.InternalError(c, fmt.Sprintf("Failed to read batch test history: %v", err))
		return
	}
	if len(runs) > maxAccountBatchTestHistoryRuns {
		runs = runs[:maxAccountBatchTestHistoryRuns]
	}
	response.Success(c, gin.H{"runs": runs})
}

// SaveBatchTestHistory creates or updates a batch test run and persists each
// account's HTML artifact to local disk, retaining only the latest 5 runs.
// PUT /api/v1/admin/accounts/batch-tests/history/:runId
func (h *AccountHandler) SaveBatchTestHistory(c *gin.Context) {
	runID := strings.TrimSpace(c.Param("runId"))
	if !isValidBatchTestRunID(runID) {
		response.BadRequest(c, "Invalid run ID")
		return
	}

	var req saveAccountBatchTestHistoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request body: "+err.Error())
		return
	}
	if len(req.Items) > maxAccountBatchTestHistoryItems {
		response.BadRequest(c, fmt.Sprintf("Too many items (max %d)", maxAccountBatchTestHistoryItems))
		return
	}

	for _, item := range req.Items {
		if item.AccountID <= 0 {
			response.BadRequest(c, "Invalid account ID in items")
			return
		}
		if len(item.HTML) > maxAccountBatchTestHTMLBytes {
			response.BadRequest(c, fmt.Sprintf("HTML output for account %d exceeds %d bytes", item.AccountID, maxAccountBatchTestHTMLBytes))
			return
		}
	}

	baseDir := h.resolveBatchTestHistoryDir()
	runDir := filepath.Join(baseDir, runID)

	h.batchTestHistoryMu.Lock()
	defer h.batchTestHistoryMu.Unlock()

	if err := os.MkdirAll(runDir, 0o755); err != nil {
		response.InternalError(c, fmt.Sprintf("Failed to prepare history directory: %v", err))
		return
	}

	now := time.Now().UTC()
	createdAt := now
	if existing, err := readBatchTestRunMeta(runDir); err == nil && existing != nil && !existing.CreatedAt.IsZero() {
		createdAt = existing.CreatedAt
	}

	seenAccounts := make(map[int64]struct{}, len(req.Items))
	persistedItems := make([]AccountBatchTestHistoryItem, 0, len(req.Items))
	for _, item := range req.Items {
		if _, dup := seenAccounts[item.AccountID]; dup {
			continue
		}
		seenAccounts[item.AccountID] = struct{}{}

		htmlPath := batchTestHTMLFilePath(runDir, item.AccountID)
		htmlTrimmed := strings.TrimSpace(item.HTML)
		if htmlTrimmed != "" {
			if err := writeFileAtomic(htmlPath, []byte(item.HTML), 0o644); err != nil {
				response.InternalError(c, fmt.Sprintf("Failed to save HTML artifact: %v", err))
				return
			}
			item.HasHTML = true
			item.HTMLSize = len(item.HTML)
		} else if item.HasHTML {
			if info, err := os.Stat(htmlPath); err == nil && !info.IsDir() {
				item.HTMLSize = int(info.Size())
			} else {
				item.HasHTML = false
				item.HTMLSize = 0
			}
		} else {
			_ = os.Remove(htmlPath)
			item.HTMLSize = 0
		}

		// Never inline full HTML into run.json; keep it solely as local .html files.
		item.HTML = ""
		if len(item.RawOutput) > maxAccountBatchTestRawBytes {
			item.RawOutput = item.RawOutput[:maxAccountBatchTestRawBytes]
		}
		persistedItems = append(persistedItems, item)
	}

	run := &AccountBatchTestHistoryRun{
		ID:              runID,
		TestType:        strings.TrimSpace(req.TestType),
		TestName:        strings.TrimSpace(req.TestName),
		Prompt:          req.Prompt,
		ReasoningEffort: strings.TrimSpace(req.ReasoningEffort),
		CreatedAt:       createdAt,
		UpdatedAt:       now,
		Summary:         summarizeBatchTestItems(persistedItems),
		Items:           persistedItems,
	}
	if run.TestType == "" {
		run.TestType = "pelican_svg"
	}

	metaBytes, err := json.MarshalIndent(run, "", "  ")
	if err != nil {
		response.InternalError(c, fmt.Sprintf("Failed to encode history metadata: %v", err))
		return
	}
	if err := writeFileAtomic(filepath.Join(runDir, "run.json"), metaBytes, 0o644); err != nil {
		response.InternalError(c, fmt.Sprintf("Failed to write history metadata: %v", err))
		return
	}

	_ = pruneBatchTestHistoryLocked(baseDir, maxAccountBatchTestHistoryRuns)

	response.Success(c, run)
}

// GetBatchTestHistoryItemHTML returns the locally saved HTML artifact for one
// account inside a persisted batch test run.
// GET /api/v1/admin/accounts/batch-tests/history/:runId/items/:accountId/html
func (h *AccountHandler) GetBatchTestHistoryItemHTML(c *gin.Context) {
	runID := strings.TrimSpace(c.Param("runId"))
	if !isValidBatchTestRunID(runID) {
		response.BadRequest(c, "Invalid run ID")
		return
	}
	accountID, err := strconv.ParseInt(c.Param("accountId"), 10, 64)
	if err != nil || accountID <= 0 {
		response.BadRequest(c, "Invalid account ID")
		return
	}

	htmlPath := batchTestHTMLFilePath(filepath.Join(h.resolveBatchTestHistoryDir(), runID), accountID)
	data, err := os.ReadFile(htmlPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			response.NotFound(c, "HTML artifact not found")
			return
		}
		response.InternalError(c, fmt.Sprintf("Failed to read HTML artifact: %v", err))
		return
	}

	response.Success(c, gin.H{"html": string(data)})
}

// DeleteBatchTestHistory removes a persisted batch test run and its HTML files.
// DELETE /api/v1/admin/accounts/batch-tests/history/:runId
func (h *AccountHandler) DeleteBatchTestHistory(c *gin.Context) {
	runID := strings.TrimSpace(c.Param("runId"))
	if !isValidBatchTestRunID(runID) {
		response.BadRequest(c, "Invalid run ID")
		return
	}

	baseDir := h.resolveBatchTestHistoryDir()
	h.batchTestHistoryMu.Lock()
	err := os.RemoveAll(filepath.Join(baseDir, runID))
	h.batchTestHistoryMu.Unlock()
	if err != nil {
		response.InternalError(c, fmt.Sprintf("Failed to delete batch test history: %v", err))
		return
	}
	response.Success(c, gin.H{"deleted": true})
}
