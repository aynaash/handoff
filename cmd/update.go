package cmd

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// Version is set at build time via -ldflags="-X github.com/aynaash/handoff/cmd.Version=vX.Y.Z".
var Version = "v0.6.1"

const githubRepo = "aynaash/handoff"

var flagCheckOnly bool

type ghRelease struct {
	TagName     string    `json:"tag_name"`
	Name        string    `json:"name"`
	HTMLURL     string    `json:"html_url"`
	PublishedAt time.Time `json:"published_at"`
	Assets      []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print the installed version of handoff",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Printf("handoff %s (%s/%s)\n", Version, runtime.GOOS, runtime.GOARCH)
	},
}

var updateCmd = &cobra.Command{
	Use:     "update",
	Aliases: []string{"upgrade", "self-update"},
	Short:   "Self-update handoff and agent skills to the latest GitHub release",
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Printf("Current version : %s (%s/%s)\n", Version, runtime.GOOS, runtime.GOARCH)
		fmt.Printf("Checking GitHub : https://github.com/%s/releases/latest ...\n", githubRepo)

		rel, err := fetchLatestRelease()
		if err != nil {
			return fmt.Errorf("failed to check latest release: %w", err)
		}

		if !isNewerVersion(Version, rel.TagName) && !strings.EqualFold(Version, "dev") {
			fmt.Printf("✓ handoff is already up to date (%s).\n", rel.TagName)
			return nil
		}

		fmt.Printf("New release available: %s -> %s\n", Version, rel.TagName)
		if flagCheckOnly {
			fmt.Printf("Run `handoff update` to install %s.\n", rel.TagName)
			return nil
		}

		assetName := fmt.Sprintf("handoff_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
		var downloadURL string
		for _, a := range rel.Assets {
			if a.Name == assetName {
				downloadURL = a.BrowserDownloadURL
				break
			}
		}
		if downloadURL == "" {
			downloadURL = fmt.Sprintf("https://github.com/%s/releases/download/%s/%s", githubRepo, rel.TagName, assetName)
		}

		exePath, err := resolveTargetBinaryPath()
		if err != nil {
			return err
		}

		fmt.Printf("Downloading %s ...\n", assetName)
		newBinBytes, err := downloadAndExtractBinary(downloadURL)
		if err != nil {
			return fmt.Errorf("download failed: %w", err)
		}

		if err := atomicReplaceBinary(exePath, newBinBytes); err != nil {
			return fmt.Errorf("replacing binary at %s: %w", exePath, err)
		}

		fmt.Printf("✓ Updated CLI binary : %s (%s)\n", exePath, rel.TagName)

		// Also refresh the installed agent skills in user-space
		_ = installSkills(false)
		return nil
	},
}

func fetchLatestRelease() (*ghRelease, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	url := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", githubRepo)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "handoff-cli/"+Version)

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned HTTP %d", resp.StatusCode)
	}

	var rel ghRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, err
	}
	return &rel, nil
}

func resolveTargetBinaryPath() (string, error) {
	if customDir := os.Getenv("HANDOFF_INSTALL_DIR"); customDir != "" {
		if err := os.MkdirAll(customDir, 0755); err != nil {
			return "", err
		}
		return filepath.Join(customDir, "handoff"), nil
	}
	exe, err := os.Executable()
	if err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		// Avoid overwriting temporary `go run` build cache binaries
		if !strings.Contains(exe, "go-build") {
			return exe, nil
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "handoff"), nil
}

func downloadAndExtractBinary(url string) ([]byte, error) {
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, url)
	}

	gzr, err := gzip.NewReader(resp.Body)
	if err != nil {
		return nil, err
	}
	defer gzr.Close()

	tr := tar.NewReader(gzr)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if filepath.Base(hdr.Name) == "handoff" && hdr.Typeflag == tar.TypeReg {
			return io.ReadAll(tr)
		}
	}
	return nil, fmt.Errorf("binary 'handoff' not found inside release archive")
}

func atomicReplaceBinary(targetPath string, data []byte) error {
	dir := filepath.Dir(targetPath)
	tmpFile, err := os.CreateTemp(dir, ".handoff-update-*")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	if _, err := tmpFile.Write(data); err != nil {
		tmpFile.Close()
		return err
	}
	if err := tmpFile.Chmod(0755); err != nil {
		tmpFile.Close()
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}
	return os.Rename(tmpPath, targetPath)
}

func isNewerVersion(current, latest string) bool {
	c := strings.TrimPrefix(strings.TrimSpace(current), "v")
	l := strings.TrimPrefix(strings.TrimSpace(latest), "v")
	if c == l || l == "" {
		return false
	}
	var cMaj, cMin, cPatch int
	var lMaj, lMin, lPatch int
	_, _ = fmt.Sscanf(c, "%d.%d.%d", &cMaj, &cMin, &cPatch)
	_, _ = fmt.Sscanf(l, "%d.%d.%d", &lMaj, &lMin, &lPatch)
	if lMaj != cMaj {
		return lMaj > cMaj
	}
	if lMin != cMin {
		return lMin > cMin
	}
	return lPatch > cPatch
}

func init() {
	rootCmd.Version = Version
	updateCmd.Flags().BoolVar(&flagCheckOnly, "check", false, "Only check if a newer version is available without installing")
	rootCmd.AddCommand(versionCmd)
	rootCmd.AddCommand(updateCmd)
}
