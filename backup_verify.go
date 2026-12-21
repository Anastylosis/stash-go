package stash

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// SQLiteMagic opens every SQLite 3 database file.
const SQLiteMagic = "SQLite format 3\x00"

const sqliteHeaderSize = 100

var (
	// ErrNotSQLite means the file does not begin with [SQLiteMagic].
	ErrNotSQLite = errors.New("stash: not a SQLite database")
	// ErrTruncatedBackup means the header describes more bytes than the file has.
	ErrTruncatedBackup = errors.New("stash: truncated backup")
	// ErrBlobsNotVerifiable means a backup with blobs is a zip, not a SQLite file.
	ErrBlobsNotVerifiable = errors.New("stash: a backup with blobs cannot be verified")
)

// VerifySQLite reports whether r, of exactly size bytes, is a whole SQLite
// database: the magic, and a header page count that agrees with size when the
// header is authoritative.
func VerifySQLite(r io.ReaderAt, size int64) error {
	n := int64(sqliteHeaderSize)
	if size < n {
		n = size
	}
	header := make([]byte, n)
	if _, err := r.ReadAt(header, 0); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("stash: reading SQLite header: %w", err)
	}

	if len(header) >= len(SQLiteMagic) && string(header[:len(SQLiteMagic)]) != SQLiteMagic {
		return fmt.Errorf("%w: file begins %q", ErrNotSQLite, printable(header[:len(SQLiteMagic)]))
	}
	if len(header) < sqliteHeaderSize {
		return fmt.Errorf("%w: got %d bytes, need %d", ErrNotSQLite, len(header), sqliteHeaderSize)
	}

	pageSize := int64(binary.BigEndian.Uint16(header[16:18]))
	if pageSize == 1 {
		pageSize = 65536
	}
	changeCounter := binary.BigEndian.Uint32(header[24:28])
	pageCount := int64(binary.BigEndian.Uint32(header[28:32]))
	validFor := binary.BigEndian.Uint32(header[92:96])

	if pageCount == 0 || changeCounter != validFor {
		return nil
	}
	if want := pageSize * pageCount; want != size {
		return fmt.Errorf("%w: header describes %d bytes (%d pages of %d), file is %d",
			ErrTruncatedBackup, want, pageCount, pageSize, size)
	}
	return nil
}

// printable renders the start of a non-database file for an error message.
func printable(b []byte) string {
	out := make([]rune, 0, len(b))
	for _, c := range b {
		if c < 0x20 || c > 0x7e {
			c = '.'
		}
		out = append(out, rune(c))
	}
	return string(out)
}

// BackupManifest records what [Client.DownloadVerifiedBackup] wrote and which
// server it came from.
type BackupManifest struct {
	File   string       `json:"file"`
	Bytes  int64        `json:"bytes"`
	SHA256 string       `json:"sha256"`
	Server BackupServer `json:"server"`
}

// BackupServer is what a manifest records about the server.
type BackupServer struct {
	Version      string `json:"version"`
	Schema       int    `json:"schema"`
	OS           string `json:"os"`
	DatabasePath string `json:"database_path"`
	SceneCount   int    `json:"scene_count"`
}

// ManifestSuffix is appended to a backup's filename to name its manifest.
const ManifestSuffix = ".manifest.json"

// DownloadVerifiedBackup backs up the database into dir, verifies it and writes
// a manifest beside it; on any failure nothing is left under a usable name.
func (c *Client) DownloadVerifiedBackup(ctx context.Context, opts BackupOptions, dir string) (BackupManifest, error) {
	if opts.IncludeBlobs {
		return BackupManifest{}, ErrBlobsNotVerifiable
	}
	server, err := c.describeForBackup(ctx)
	if err != nil {
		return BackupManifest{}, err
	}

	raw, err := c.backup(ctx, opts, true)
	if err != nil {
		return BackupManifest{}, fmt.Errorf("stash: backing up database: %w", err)
	}
	loc, err := c.resolveServerURL(raw)
	if err != nil {
		return BackupManifest{}, err
	}
	name := filepath.Base(loc.Path)
	if name == "." || name == "/" || name == "" {
		return BackupManifest{}, fmt.Errorf("stash: backing up database: server returned no file name in %q", loc.Path)
	}

	// Stash names a backup by the second, so two at once can share a name.
	dest := filepath.Join(dir, name)
	if _, err := os.Lstat(dest); err == nil {
		return BackupManifest{}, fmt.Errorf("stash: a backup is already at %s", dest)
	}
	partPath := dest + ".part"
	part, err := os.OpenFile(partPath, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return BackupManifest{}, fmt.Errorf("stash: creating %s: %w", partPath, err)
	}
	defer func() {
		_ = part.Close()
		_ = os.Remove(partPath)
	}()

	sum := sha256.New()
	_, written, err := c.downloadServerFile(ctx, raw, io.MultiWriter(part, sum), "backup")
	if err != nil {
		return BackupManifest{}, err
	}
	if err := part.Sync(); err != nil {
		return BackupManifest{}, fmt.Errorf("stash: flushing %s: %w", partPath, err)
	}
	if err := VerifySQLite(part, written); err != nil {
		return BackupManifest{}, err
	}
	if err := part.Close(); err != nil {
		return BackupManifest{}, fmt.Errorf("stash: closing %s: %w", partPath, err)
	}

	if err := os.Rename(partPath, dest); err != nil {
		return BackupManifest{}, fmt.Errorf("stash: moving backup into place: %w", err)
	}

	m := BackupManifest{
		File:   name,
		Bytes:  written,
		SHA256: hex.EncodeToString(sum.Sum(nil)),
		Server: server,
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		_ = os.Remove(dest)
		return BackupManifest{}, fmt.Errorf("stash: encoding manifest: %w", err)
	}
	if err := os.WriteFile(dest+ManifestSuffix, append(b, '\n'), 0o644); err != nil {
		_ = os.Remove(dest)
		_ = os.Remove(dest + ManifestSuffix)
		return BackupManifest{}, fmt.Errorf("stash: writing manifest: %w", err)
	}
	return m, nil
}

// describeForBackup gathers the manifest's server record and refuses a server
// that is not ready.
func (c *Client) describeForBackup(ctx context.Context) (BackupServer, error) {
	status, err := c.SystemStatus(ctx)
	if err != nil {
		return BackupServer{}, err
	}
	if !status.Ready() {
		return BackupServer{}, fmt.Errorf("stash: backing up database: server is not ready: status %s", status.Status)
	}
	version, err := c.ServerVersion(ctx)
	if err != nil {
		return BackupServer{}, err
	}
	stats, err := c.LibraryStats(ctx)
	if err != nil {
		return BackupServer{}, err
	}
	data, err := c.Execute(ctx, `{ systemStatus { os } }`, nil)
	if err != nil {
		return BackupServer{}, fmt.Errorf("stash: reading server OS: %w", err)
	}
	var osResult struct {
		SystemStatus struct {
			OS string `json:"os"`
		} `json:"systemStatus"`
	}
	if err := json.Unmarshal(data, &osResult); err != nil {
		return BackupServer{}, fmt.Errorf("stash: decoding server OS: %w", err)
	}

	server := BackupServer{
		Version:      version.Version,
		OS:           osResult.SystemStatus.OS,
		DatabasePath: status.DatabasePath,
		SceneCount:   stats.SceneCount,
	}
	if status.DatabaseSchema != nil {
		server.Schema = *status.DatabaseSchema
	}
	return server, nil
}
