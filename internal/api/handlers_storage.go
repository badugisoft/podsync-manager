package api

import (
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/badugisoft/podsync-manager/internal/storage"
	"github.com/go-chi/chi/v5"
)

const maxCoverUploadBytes = 10 << 20 // 10 MB

var coverFeedIDRegex = regexp.MustCompile(`^[a-z0-9_]+$`)

func HandleStorageCalculate(w http.ResponseWriter, r *http.Request) {
	stats, err := storage.CalculateStorageUsage(r.Context())
	if err != nil {
		JSON(w, http.StatusInternalServerError, map[string]any{
			"ok":   false,
			"code": err.Error(),
		})
		return
	}
	JSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"stats": stats,
	})
}

func HandleUploadFeedCover(w http.ResponseWriter, r *http.Request) {
	feedID := strings.ToLower(strings.TrimSpace(chi.URLParam(r, "id")))
	if !coverFeedIDRegex.MatchString(feedID) {
		JSON(w, http.StatusBadRequest, map[string]any{
			"ok":    false,
			"error": "Invalid feed ID",
		})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxCoverUploadBytes+1024*1024)
	if err := r.ParseMultipartForm(maxCoverUploadBytes); err != nil {
		JSON(w, http.StatusBadRequest, map[string]any{
			"ok":    false,
			"error": "Failed to parse upload or file exceeds 10MB limit",
		})
		return
	}

	file, _, err := r.FormFile("file")
	if err != nil {
		JSON(w, http.StatusBadRequest, map[string]any{
			"ok":    false,
			"error": "Image file is required",
		})
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxCoverUploadBytes+1))
	if err != nil {
		JSON(w, http.StatusBadRequest, map[string]any{
			"ok":    false,
			"error": "Failed to read uploaded file",
		})
		return
	}
	if len(data) == 0 || len(data) > maxCoverUploadBytes {
		JSON(w, http.StatusBadRequest, map[string]any{
			"ok":    false,
			"error": "Image file must be between 1 byte and 10MB",
		})
		return
	}

	contentType := http.DetectContentType(data)
	var ext string
	switch contentType {
	case "image/jpeg":
		ext = "jpg"
	case "image/png":
		ext = "png"
	case "image/webp":
		ext = "webp"
	case "image/gif":
		ext = "gif"
	default:
		JSON(w, http.StatusBadRequest, map[string]any{
			"ok":    false,
			"error": "Unsupported image type. Allowed: JPG, PNG, WebP, GIF",
		})
		return
	}

	res, err := storage.UploadCoverImage(r.Context(), feedID, data, contentType, ext)
	if err != nil {
		status := http.StatusInternalServerError
		if err.Error() == "ERR_S3_CREDENTIALS_MISSING" {
			status = http.StatusBadRequest
		}
		JSON(w, status, map[string]any{
			"ok":    false,
			"error": err.Error(),
			"code":  err.Error(),
		})
		return
	}

	JSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"url":         res.URL,
		"key":         res.Key,
		"storageType": res.StorageType,
		"size":        res.Size,
		"contentType": res.ContentType,
	})
}

func HandleDeleteFeedCover(w http.ResponseWriter, r *http.Request) {
	feedID := strings.ToLower(strings.TrimSpace(chi.URLParam(r, "id")))
	if !coverFeedIDRegex.MatchString(feedID) {
		JSON(w, http.StatusBadRequest, map[string]any{
			"ok":    false,
			"error": "Invalid feed ID",
		})
		return
	}

	if err := storage.DeleteCoverImage(r.Context(), feedID); err != nil {
		status := http.StatusInternalServerError
		if err.Error() == "ERR_S3_CREDENTIALS_MISSING" {
			status = http.StatusBadRequest
		}
		JSON(w, status, map[string]any{
			"ok":    false,
			"error": err.Error(),
			"code":  err.Error(),
		})
		return
	}

	JSON(w, http.StatusOK, map[string]any{
		"ok": true,
	})
}

func HandleScanOrphanFiles(w http.ResponseWriter, r *http.Request) {
	graceMinutes := 60
	if rawGrace := strings.TrimSpace(r.URL.Query().Get("graceMinutes")); rawGrace != "" {
		if parsed, err := strconv.Atoi(rawGrace); err == nil {
			graceMinutes = parsed
		}
	}

	result, err := storage.ScanOrphanFiles(r.Context(), graceMinutes)
	if err != nil {
		status := http.StatusInternalServerError
		if err.Error() == "ERR_S3_CREDENTIALS_MISSING" {
			status = http.StatusBadRequest
		}
		JSON(w, status, map[string]any{
			"ok":    false,
			"error": err.Error(),
			"code":  err.Error(),
		})
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	JSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"result": result,
	})
}

func HandleDeleteOrphanFiles(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		Keys []string `json:"keys"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || len(payload.Keys) == 0 {
		JSON(w, http.StatusBadRequest, map[string]any{
			"ok":    false,
			"error": "At least one file key is required",
		})
		return
	}

	res, err := storage.DeleteOrphanFiles(r.Context(), payload.Keys)
	if err != nil {
		status := http.StatusInternalServerError
		if err.Error() == "ERR_S3_CREDENTIALS_MISSING" {
			status = http.StatusBadRequest
		}
		JSON(w, status, map[string]any{
			"ok":    false,
			"error": err.Error(),
			"code":  err.Error(),
		})
		return
	}

	JSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"deletedKeys":  res.DeletedKeys,
		"failedKeys":   res.FailedKeys,
		"deletedCount": res.DeletedCount,
	})
}
