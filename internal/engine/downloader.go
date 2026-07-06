package engine

import (
	"archive/zip"
	"database/sql"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// DownloadAndExtractPack downloads the ZIP file for the specified JLPT level from GitHub Releases
// and extracts it to the local data/audio directory, seeding its contents into the SQLite database.
func DownloadAndExtractPack(db *sql.DB, level string, repoURL string) error {
	// 1. Construct target download URL
	// Default target repository: https://github.com/manushaurya/jlpt-adapt
	cleanRepo := strings.TrimSuffix(repoURL, ".git")
	downloadURL := fmt.Sprintf("%s/releases/download/v1.0.0/%s_audio.zip", cleanRepo, strings.ToLower(level))

	// Create temp download directory
	tmpDir := filepath.Join("data", "tmp")
	if err := os.MkdirAll(tmpDir, 0755); err != nil {
		return fmt.Errorf("failed to create temp dir: %w", err)
	}

	zipPath := filepath.Join(tmpDir, fmt.Sprintf("%s_audio.zip", strings.ToLower(level)))

	// 2. Fetch file via HTTP
	resp, err := http.Get(downloadURL)
	if err != nil {
		return fmt.Errorf("failed to fetch download package: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("failed to download: server returned status %s", resp.Status)
	}

	out, err := os.Create(zipPath)
	if err != nil {
		return fmt.Errorf("failed to create temp zip file: %w", err)
	}
	defer out.Close()

	if _, err = io.Copy(out, resp.Body); err != nil {
		return fmt.Errorf("failed to save zip payload: %w", err)
	}
	out.Close() // Ensure closed before extraction

	// 3. Extract ZIP contents
	destDir := filepath.Join("data", "audio", strings.ToLower(level))
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return fmt.Errorf("failed to create destination dir: %w", err)
	}

	archive, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("failed to open zip archive: %w", err)
	}
	defer archive.Close()

	var metadataPath string

	for _, file := range archive.File {
		filePath := filepath.Join(destDir, file.Name)
		if file.FileInfo().IsDir() {
			os.MkdirAll(filePath, file.Mode())
			continue
		}

		if err := os.MkdirAll(filepath.Dir(filePath), 0755); err != nil {
			return err
		}

		dstFile, err := os.OpenFile(filePath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, file.Mode())
		if err != nil {
			return err
		}

		fileInArchive, err := file.Open()
		if err != nil {
			dstFile.Close()
			return err
		}

		if _, err = io.Copy(dstFile, fileInArchive); err != nil {
			dstFile.Close()
			fileInArchive.Close()
			return err
		}

		dstFile.Close()
		fileInArchive.Close()

		if strings.HasSuffix(file.Name, "metadata.tsv") {
			metadataPath = filePath
		}
	}

	// Clean up temporary ZIP
	os.Remove(zipPath)

	// 4. Parse metadata and seed SQLite audio_pool
	if metadataPath == "" {
		return fmt.Errorf("metadata.tsv not found in ZIP archive")
	}

	metaFile, err := os.Open(metadataPath)
	if err != nil {
		return fmt.Errorf("failed to open metadata file: %w", err)
	}
	defer metaFile.Close()

	reader := csv.NewReader(metaFile)
	reader.Comma = '\t'

	// Skip header line
	if _, err = reader.Read(); err != nil {
		return fmt.Errorf("failed to read metadata header: %w", err)
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`
		INSERT OR IGNORE INTO audio_pool (audio_filename, transcript, english_translation, jlpt_level, difficulty_b)
		VALUES (?, ?, ?, ?, ?)
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("failed to read metadata line: %w", err)
		}

		if len(record) < 5 {
			continue // Skip incomplete lines
		}

		filename := record[0]
		transcript := record[1]
		translation := record[2]
		jlptLevel := record[3]
		difficulty, err := strconv.ParseFloat(record[4], 64)
		if err != nil {
			difficulty = 0.0 // Default fallback
		}

		// Ensure filepath is stored relative to media storage
		relativeFilename := filepath.Join("data", "audio", strings.ToLower(level), filename)

		if _, err = stmt.Exec(relativeFilename, transcript, translation, jlptLevel, difficulty); err != nil {
			return fmt.Errorf("failed to insert audio metadata: %w", err)
		}
	}

	// Commit data seeding
	if err = tx.Commit(); err != nil {
		return err
	}

	// 5. Mark pack as downloaded
	_, err = db.Exec(`INSERT OR REPLACE INTO downloaded_packs (level_name) VALUES (?)`, strings.ToUpper(level))
	if err != nil {
		return fmt.Errorf("failed to log downloaded pack state: %w", err)
	}

	return nil
}
