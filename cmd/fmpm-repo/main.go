package main

import (
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type mockPkg struct {
	Name         string
	Version      string
	Architecture string
	Description  string
	DownloadSize int64
	InstallSize  int64
	Checksum     string
	URL          string
	Metadata     string
	Deps         []string
}

var mockPackages = []mockPkg{
	{"bash", "5.2.37", "x86_64", "Bourne Again SHell", 850_000, 4_200_000, "", "bash-5.2.37.fmp", `{"name":"bash","version":"5.2.37","arch":"x86_64"}`, nil},
	{"coreutils", "9.6", "x86_64", "GNU core utilities", 1_200_000, 8_500_000, "", "coreutils-9.6.fmp", `{"name":"coreutils","version":"9.6","arch":"x86_64"}`, nil},
	{"curl", "8.11.1", "x86_64", "URL retrieval tool", 320_000, 1_800_000, "", "curl-8.11.1.fmp", `{"name":"curl","version":"8.11.1","arch":"x86_64"}`, []string{"openssl"}},
	{"diffutils", "3.10", "x86_64", "GNU diff utilities", 180_000, 900_000, "", "diffutils-3.10.fmp", `{"name":"diffutils","version":"3.10","arch":"x86_64"}`, nil},
	{"findutils", "4.10.0", "x86_64", "GNU find utilities", 250_000, 1_200_000, "", "findutils-4.10.0.fmp", `{"name":"findutils","version":"4.10.0","arch":"x86_64"}`, nil},
	{"gawk", "5.3.1", "x86_64", "GNU awk", 420_000, 2_100_000, "", "gawk-5.3.1.fmp", `{"name":"gawk","version":"5.3.1","arch":"x86_64"}`, nil},
	{"git", "2.48.1", "x86_64", "Distributed version control system", 2_400_000, 14_000_000, "", "git-2.48.1.fmp", `{"name":"git","version":"2.48.1","arch":"x86_64"}`, []string{"curl", "openssl", "zlib"}},
	{"grep", "3.11", "x86_64", "GNU grep", 220_000, 1_100_000, "", "grep-3.11.fmp", `{"name":"grep","version":"3.11","arch":"x86_64"}`, nil},
	{"gzip", "1.13", "x86_64", "GNU gzip", 160_000, 800_000, "", "gzip-1.13.fmp", `{"name":"gzip","version":"1.13","arch":"x86_64"}`, nil},
	{"htop", "3.3.0", "x86_64", "Interactive process viewer", 180_000, 950_000, "", "htop-3.3.0.fmp", `{"name":"htop","version":"3.3.0","arch":"x86_64"}`, []string{"ncurses"}},
	{"less", "668", "x86_64", "Pager program", 170_000, 850_000, "", "less-668.fmp", `{"name":"less","version":"668","arch":"x86_64"}`, nil},
	{"nano", "8.3", "x86_64", "GNU nano text editor", 310_000, 1_600_000, "", "nano-8.3.fmp", `{"name":"nano","version":"8.3","arch":"x86_64"}`, nil},
	{"ncurses", "6.5", "x86_64", "Terminal handling library", 550_000, 2_800_000, "", "ncurses-6.5.fmp", `{"name":"ncurses","version":"6.5","arch":"x86_64"}`, nil},
	{"openssh", "9.9", "x86_64", "OpenSSH client and server", 1_100_000, 5_500_000, "", "openssh-9.9.fmp", `{"name":"openssh","version":"9.9","arch":"x86_64"}`, []string{"openssl"}},
	{"openssl", "3.4.1", "x86_64", "OpenSSL cryptography library", 2_800_000, 15_000_000, "", "openssl-3.4.1.fmp", `{"name":"openssl","version":"3.4.1","arch":"x86_64"}`, nil},
	{"procps-ng", "4.0.5", "x86_64", "Process monitoring utilities", 340_000, 1_900_000, "", "procps-ng-4.0.5.fmp", `{"name":"procps-ng","version":"4.0.5","arch":"x86_64"}`, nil},
	{"sed", "4.9", "x86_64", "GNU sed stream editor", 150_000, 750_000, "", "sed-4.9.fmp", `{"name":"sed","version":"4.9","arch":"x86_64"}`, nil},
	{"sudo", "1.9.16", "x86_64", "Execute commands as root", 460_000, 2_300_000, "", "sudo-1.9.16.fmp", `{"name":"sudo","version":"1.9.16","arch":"x86_64"}`, nil},
	{"systemd", "257", "x86_64", "System and service manager", 5_200_000, 28_000_000, "", "systemd-257.fmp", `{"name":"systemd","version":"257","arch":"x86_64"}`, []string{"util-linux"}},
	{"tar", "1.35", "x86_64", "GNU tar archiver", 520_000, 2_600_000, "", "tar-1.35.fmp", `{"name":"tar","version":"1.35","arch":"x86_64"}`, nil},
	{"util-linux", "2.40.4", "x86_64", "Miscellaneous system utilities", 1_500_000, 7_500_000, "", "util-linux-2.40.4.fmp", `{"name":"util-linux","version":"2.40.4","arch":"x86_64"}`, nil},
	{"vim", "9.1", "x86_64", "Vi Improved text editor", 1_800_000, 9_000_000, "", "vim-9.1.fmp", `{"name":"vim","version":"9.1","arch":"x86_64"}`, []string{"ncurses"}},
	{"wget", "1.25.0", "x86_64", "Non-interactive network downloader", 280_000, 1_400_000, "", "wget-1.25.0.fmp", `{"name":"wget","version":"1.25.0","arch":"x86_64"}`, []string{"openssl"}},
	{"which", "2.21", "x86_64", "Locate a command", 40_000, 200_000, "", "which-2.21.fmp", `{"name":"which","version":"2.21","arch":"x86_64"}`, nil},
	{"zlib", "1.3.1", "x86_64", "Compression library", 130_000, 650_000, "", "zlib-1.3.1.fmp", `{"name":"zlib","version":"1.3.1","arch":"x86_64"}`, nil},
	{"zstd", "1.5.7", "x86_64", "Zstandard compression", 480_000, 2_400_000, "", "zstd-1.5.7.fmp", `{"name":"zstd","version":"1.5.7","arch":"x86_64"}`, nil},
}

func main() {
	output := flag.String("o", "repo.db", "Output path for repo.db")
	serveAddr := flag.String("serve", "", "Serve repo.db via HTTP on this addr (e.g. :8080)")
	flag.Parse()

	if err := os.MkdirAll(filepath.Dir(*output), 0755); err != nil {
		fmt.Fprintf(os.Stderr, "mkdir: %v\n", err)
		os.Exit(1)
	}
	db, err := sql.Open("sqlite", *output)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer db.Close()

	if _, err := db.Exec(`PRAGMA journal_mode=DELETE`); err != nil {
		fmt.Fprintf(os.Stderr, "journal: %v\n", err)
		os.Exit(1)
	}

	schema := []string{
		`CREATE TABLE repo_meta (key TEXT PRIMARY KEY, value TEXT)`,
		`CREATE TABLE packages (
			name         TEXT NOT NULL,
			version      TEXT NOT NULL,
			architecture TEXT NOT NULL,
			description  TEXT,
			download_size INTEGER DEFAULT 0,
			install_size  INTEGER DEFAULT 0,
			sha256       TEXT,
			url          TEXT,
			metadata     TEXT
		)`,
		`CREATE INDEX idx_pkg_name ON packages(name)`,
		`CREATE INDEX idx_pkg_name_ver ON packages(name, version, architecture)`,
	}
	for _, stmt := range schema {
		if _, err := db.Exec(stmt); err != nil {
			fmt.Fprintf(os.Stderr, "schema: %v\n", err)
			os.Exit(1)
		}
	}

	now := time.Now().UTC().Format(time.RFC3339)
	meta := map[string]string{
		"schema_version": "1",
		"generated_at":   now,
		"generator":      "fmpm-repo",
	}
	for k, v := range meta {
		db.Exec(`INSERT INTO repo_meta (key, value) VALUES (?, ?)`, k, v)
	}

	tx, err := db.Begin()
	if err != nil {
		fmt.Fprintf(os.Stderr, "tx: %v\n", err)
		os.Exit(1)
	}

	stmt, err := tx.Prepare(`INSERT INTO packages
		(name, version, architecture, description, download_size, install_size, sha256, url, metadata)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		fmt.Fprintf(os.Stderr, "prepare: %v\n", err)
		os.Exit(1)
	}
	defer stmt.Close()

	for _, p := range mockPackages {
		deps := "[]"
		if p.Deps != nil {
			b, _ := json.Marshal(p.Deps)
			deps = string(b)
		}
		metaMap := map[string]any{
			"name":    p.Name,
			"version": p.Version,
			"arch":    p.Architecture,
			"desc":    p.Description,
			"deps":    deps,
		}
		metaJSON, _ := json.Marshal(metaMap)
		if _, err := stmt.Exec(p.Name, p.Version, p.Architecture, p.Description,
			p.DownloadSize, p.InstallSize, p.Checksum, p.URL, string(metaJSON)); err != nil {
			fmt.Fprintf(os.Stderr, "insert %s: %v\n", p.Name, err)
			os.Exit(1)
		}
	}

	if err := tx.Commit(); err != nil {
		fmt.Fprintf(os.Stderr, "commit: %v\n", err)
		os.Exit(1)
	}

	abs, _ := filepath.Abs(*output)
	fmt.Printf("wrote %d packages to %s\n", len(mockPackages), abs)

	if *serveAddr != "" {
		dir := filepath.Dir(*output)
		fs := http.FileServer(http.Dir(dir))
		http.Handle("/", fs)
		fmt.Printf("serving repo.db on http://%s/\n", *serveAddr)
		if err := http.ListenAndServe(*serveAddr, nil); err != nil {
			fmt.Fprintf(os.Stderr, "serve: %v\n", err)
			os.Exit(1)
		}
	}
}
