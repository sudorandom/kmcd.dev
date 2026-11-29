package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os/exec"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/mxschmitt/playwright-go"
)

// assets from the assets directory can be referenced
const d2WorkingDirectory = "assets"

type browserPool struct {
	mu      sync.Mutex
	pw      *playwright.Playwright
	browser playwright.Browser
}

func (p *browserPool) get() (playwright.Browser, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.browser != nil {
		return p.browser, nil
	}
	pw, err := playwright.Run()
	if err != nil {
		return nil, fmt.Errorf("could not start playwright: %w", err)
	}
	browser, err := pw.Chromium.Launch()
	if err != nil {
		_ = pw.Stop()
		return nil, fmt.Errorf("could not launch browser: %w", err)
	}
	p.pw = pw
	p.browser = browser
	return p.browser, nil
}

func (p *browserPool) close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.browser != nil {
		_ = p.browser.Close()
		p.browser = nil
	}
	if p.pw != nil {
		_ = p.pw.Stop()
		p.pw = nil
	}
}

func handleSVGToPNG(pool *browserPool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		log.Println("INFO: Received request for /svg-to-png")
		svgData, err := io.ReadAll(r.Body)
		if err != nil {
			log.Printf("ERROR: Could not read request body: %v", err)
			http.Error(w, "Could not read request body", http.StatusBadRequest)
			return
		}
		defer r.Body.Close()

		browser, err := pool.get()
		if err != nil {
			log.Printf("ERROR: %v", err)
			http.Error(w, "Could not initialize browser", http.StatusInternalServerError)
			return
		}

		page, err := browser.NewPage(playwright.BrowserNewPageOptions{
			Viewport: &playwright.Size{
				Width:  1200,
				Height: 630,
			},
		})
		if err != nil {
			log.Printf("ERROR: Could not create page: %v", err)
			http.Error(w, "Could not create page", http.StatusInternalServerError)
			return
		}
		defer page.Close()

		htmlContent := `<style>html, body { margin: 0; padding: 0; overflow: hidden; } svg { display: block; width: 1200px; height: 630px; }</style>` + string(svgData)
		if err = page.SetContent(htmlContent); err != nil {
			log.Printf("ERROR: Could not set page content: %v", err)
			http.Error(w, "Could not set page content", http.StatusInternalServerError)
			return
		}

		svgElement, err := page.QuerySelector("svg")
		if err != nil {
			log.Printf("ERROR: Could not find SVG element on page: %v", err)
			http.Error(w, "Could not find SVG element", http.StatusInternalServerError)
			return
		}

		screenshotBytes, err := svgElement.Screenshot(playwright.ElementHandleScreenshotOptions{
			Type: playwright.ScreenshotTypePng,
		})
		if err != nil {
			log.Printf("ERROR: Could not take screenshot: %v", err)
			http.Error(w, "Could not take screenshot", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "image/png")
		w.Write(screenshotBytes)
	}
}

func handleRenderRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	log.Println("INFO: Received request for /render")
	requestBody, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "Could not read request body", http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	output, err := renderD2(string(requestBody))
	if err != nil {
		log.Printf("ERROR: D2 render failed: %v", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "image/svg+xml")
	w.Write([]byte(output))
}

func renderD2(content string) (string, error) {
	command := exec.Command(
		"d2",
		"--sketch",
		"--theme",
		"200",
		"--pad",
		"20",
		"-",
	)
	command.Stdin = bytes.NewBuffer([]byte(content))
	command.Dir = d2WorkingDirectory
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return "", fmt.Errorf("d2 execution failed: %s\n%s", err, stderr.String())
		}
		return "", fmt.Errorf("d2 command failed: %w", err)
	}
	return string(output), nil
}

func main() {
	pool := &browserPool{}
	defer pool.close()

	const addr = "127.0.0.1:7001"
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /render", handleRenderRequest)
	mux.HandleFunc("POST /render", handleRenderRequest)
	mux.HandleFunc("POST /svg-to-png", handleSVGToPNG(pool))

	srv := &http.Server{Addr: addr, Handler: mux}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	log.Printf("Starting server on: http://%s\n", addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("http: %s", err)
	}
}
