package relay

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"
)

const containerKey = "/run/cude/admin"
const version = "0.27.0-preview.7"

func dashboardLink() error {
	data, err := os.ReadFile(containerKey)
	if err != nil || len(data) != 64 {
		return errors.New("The container dashboard is not ready.")
	}
	port, err := strconv.Atoi(os.Getenv("CUDE_PORT"))
	if err != nil || port < 1 || port > 65535 {
		return errors.New("Invalid dashboard port.")
	}
	fmt.Printf("Open this private dashboard link locally. Keep it secret.\nhttp://127.0.0.1:%d/#%s\n", port, data)
	return nil
}

func checkHealth() error {
	client := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{Proxy: nil}}
	res, err := client.Get("http://127.0.0.1:7341/healthz")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New("Hub unavailable.")
	}
	return nil
}

var downloadName = regexp.MustCompile("^(cude-(linux|darwin)-(amd64|arm64)|SHA256SUMS|VERSION)$")

func serveDownload(w http.ResponseWriter, r *http.Request, dir string) {
	name := filepath.Base(r.URL.Path)
	if dir == "" || (r.Method != "GET" && r.Method != "HEAD") || !downloadName.MatchString(name) || r.URL.Path != "/downloads/"+name {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment; filename="+name)
	http.ServeFile(w, r, filepath.Join(dir, name))
}
