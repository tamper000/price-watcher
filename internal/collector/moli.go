package collector

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"strings"
	"time"

	"price-watcher/internal/cookies"
)

type Page struct {
	Status   int    `json:"status"`
	FinalURL string `json:"final_url"`
	HTML     string `json:"html"`
}

type Fetcher interface {
	Fetch(ctx context.Context, url string) (Page, string)
}

// Новый фронт WB использует Web Locks API, которого нет в fetch-движке Moli.
const locksPolyfill = `if(!navigator.locks){let t=Promise.resolve();Object.defineProperty(navigator,"locks",{configurable:true,value:{request(n,o,c){if(typeof o==="function"){c=o;o={}}const r=t.then(()=>c({name:n,mode:(o&&o.mode)||"exclusive"}));t=r.catch(()=>{});return r}}})}`

type MoliFetcher struct {
	Timeout time.Duration
}

func (f *MoliFetcher) Fetch(ctx context.Context, url string) (Page, string) {
	paths, err := cookies.Resolve()
	if err != nil {
		return Page{}, "Не удалось подготовить постоянный профиль Moli и cookies"
	}
	if err := paths.Prepare(); err != nil {
		return Page{}, "Не удалось подготовить постоянный профиль Moli и cookies"
	}
	lock, err := paths.Lock()
	if err != nil {
		return Page{}, "Не удалось подготовить постоянный профиль Moli и cookies"
	}
	defer lock.Unlock()
	if info, err := statFile(paths.CookieFile); err == nil && !info.IsDir() {
		_ = chmodFile(paths.CookieFile, 0o600)
	}
	bin, err := exec.LookPath("moli")
	if err != nil {
		return Page{}, "Команда moli недоступна"
	}
	timeout := f.Timeout
	if timeout <= 0 {
		timeout = 40 * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	wildberries := strings.Contains(url, "wildberries.ru")
	args := []string{"fetch", "--block-private-networks", "--profile-dir", paths.ProfileDir,
		"--cookie-jar", paths.CookieFile, "--dump", "json", "--wait", "domcontentloaded"}
	if wildberries {
		args = append(args, "--document-start-script", locksPolyfill, "--delay-ms", "3000", "--timeout-ms", "30000")
	}
	if _, err := statFile(paths.CookieFile); err == nil {
		args = append(args, "--cookie-file", paths.CookieFile)
	}
	args = append(args, url)

	shellArgs := append([]string{"-c", `umask 077; exec "$@"`, "sh", bin}, args...)
	cmd := exec.CommandContext(runCtx, "/bin/sh", shellArgs...)
	output, err := cmd.Output()
	if runCtx.Err() != nil {
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			return Page{}, "Тайм-аут Moli"
		}
		return Page{}, "Сбор отменён"
	}
	if err != nil {
		return Page{}, "Не удалось загрузить страницу через Moli"
	}
	var page Page
	if err := json.Unmarshal(output, &page); err != nil {
		return Page{}, "Не удалось загрузить страницу через Moli"
	}
	return page, ""
}
