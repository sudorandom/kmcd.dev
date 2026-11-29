package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/mxschmitt/playwright-go"
)

// Renderer renders SVG diagrams, covers, Chart.js charts, and D2 diagrams into crisp PNGs.
type Renderer struct {
	Theme    string // "light" or "dark"
	CacheDir string // Optional content-hash PNG cache directory (e.g. .hugo_cache/devto)
	pw       *playwright.Playwright
	browser  playwright.Browser
}

// Close shuts down the Playwright browser if it was started.
func (r *Renderer) Close() {
	if r.browser != nil {
		_ = r.browser.Close()
		r.browser = nil
	}
	if r.pw != nil {
		_ = r.pw.Stop()
		r.pw = nil
	}
}

func (r *Renderer) ensureBrowser() (playwright.Browser, error) {
	if r.browser != nil {
		return r.browser, nil
	}
	pw, err := playwright.Run()
	if err != nil {
		return nil, fmt.Errorf("start playwright: %w", err)
	}
	browser, err := pw.Chromium.Launch()
	if err != nil {
		_ = pw.Stop()
		return nil, fmt.Errorf("launch chromium: %w", err)
	}
	r.pw = pw
	r.browser = browser
	return browser, nil
}

// RenderAll executes every render task in order, writing output PNGs to disk.
// When CacheDir is set, identical inputs are served from cache without launching Chromium.
func (r *Renderer) RenderAll(tasks []RenderTask) error {
	if len(tasks) == 0 {
		return nil
	}
	if r.Theme == "" {
		r.Theme = "light"
	}
	for _, t := range tasks {
		if err := os.MkdirAll(filepath.Dir(t.OutputPath), 0o755); err != nil {
			return fmt.Errorf("mkdir %s: %w", filepath.Dir(t.OutputPath), err)
		}

		var cachePath string
		if r.CacheDir != "" {
			if key, err := r.cacheKey(t); err == nil {
				cachePath = filepath.Join(r.CacheDir, key+".png")
				if data, err := os.ReadFile(cachePath); err == nil && len(data) > 0 {
					if err := os.WriteFile(t.OutputPath, data, 0o644); err != nil {
						return fmt.Errorf("write cached %s: %w", t.OutputPath, err)
					}
					continue
				}
			}
		}

		var err error
		switch t.Kind {
		case RenderCover:
			err = r.renderCoverSVG(t.SourcePath, t.OutputPath)
		case RenderSVG:
			err = r.renderDiagramSVG(t.SourcePath, t.OutputPath)
		case RenderChart:
			err = r.renderChart(t, t.OutputPath)
		case RenderD2:
			err = r.renderD2(t.RawContent, t.OutputPath)
		default:
			err = fmt.Errorf("unknown render task kind: %s", t.Kind)
		}
		if err != nil {
			return fmt.Errorf("render %s (%s): %w", t.OutputPath, t.Kind, err)
		}

		if cachePath != "" {
			if data, err := os.ReadFile(t.OutputPath); err == nil && len(data) > 0 {
				if err := os.MkdirAll(r.CacheDir, 0o755); err == nil {
					_ = os.WriteFile(cachePath, data, 0o644)
				}
			}
		}
	}
	return nil
}

func (r *Renderer) cacheKey(t RenderTask) (string, error) {
	h := sha256.New()
	fmt.Fprintf(h, "v1|%s|%s|%s|%s|", t.Kind, r.Theme, t.ChartUnit, t.ChartSort)
	if t.SourcePath != "" {
		data, err := os.ReadFile(t.SourcePath)
		if err != nil {
			return "", err
		}
		h.Write(data)
	} else {
		h.Write([]byte(t.RawContent))
	}
	return hex.EncodeToString(h.Sum(nil))[:24], nil
}

var (
	viewBoxRe = regexp.MustCompile(`viewBox\s*=\s*"([^"]+)"`)
	svgOpenRe = regexp.MustCompile(`<svg\b[^>]*>`)
	rectTagRe = regexp.MustCompile(`<rect\b[^>]*>`)
	xmlDeclRe = regexp.MustCompile(`^<\?xml[^>]*\?>\s*`)
)

func svgHasBackgroundRect(svg string, vbWidth float64) bool {
	for _, tag := range rectTagRe.FindAllString(svg, 5) {
		attrs := parseAttrs(tag)
		fill := strings.TrimSpace(strings.ToLower(attrs["fill"]))
		if fill == "" || fill == "none" || fill == "transparent" {
			continue
		}
		wAttr := strings.TrimSpace(attrs["width"])
		if wAttr == "100%" {
			return true
		}
		if wVal, err := strconv.ParseFloat(strings.TrimSuffix(wAttr, "px"), 64); err == nil {
			if vbWidth > 0 && wVal >= vbWidth*0.9 {
				return true
			}
		}
	}
	return false
}

func parseViewBox(svg string) (w, h float64, ok bool) {
	m := viewBoxRe.FindStringSubmatch(svg)
	if len(m) < 2 {
		return 0, 0, false
	}
	fields := strings.Fields(strings.ReplaceAll(m[1], ",", " "))
	if len(fields) != 4 {
		return 0, 0, false
	}
	w, err1 := strconv.ParseFloat(fields[2], 64)
	h, err2 := strconv.ParseFloat(fields[3], 64)
	if err1 != nil || err2 != nil || w <= 0 || h <= 0 {
		return 0, 0, false
	}
	return w, h, true
}

func (r *Renderer) renderCoverSVG(srcPath, outPath string) error {
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", srcPath, err)
	}
	svgStr := xmlDeclRe.ReplaceAllString(string(raw), "")
	// Ensure cover fills 1000x420 (dev.to recommended cover size) cleanly without letterboxing.
	svgStr = svgOpenRe.ReplaceAllStringFunc(svgStr, func(openTag string) string {
		if strings.Contains(openTag, "preserveAspectRatio=") {
			return openTag
		}
		return strings.TrimSuffix(openTag, ">") + ` preserveAspectRatio="xMidYMid slice">`
	})

	browser, err := r.ensureBrowser()
	if err != nil {
		return err
	}
	page, err := browser.NewPage(playwright.BrowserNewPageOptions{
		Viewport: &playwright.Size{Width: 1000, Height: 420},
		DeviceScaleFactor: playwright.Float(2),
	})
	if err != nil {
		return fmt.Errorf("new page: %w", err)
	}
	defer page.Close()

	doc := fmt.Sprintf(`<!doctype html>
<html>
<head><meta charset="utf-8"><style>
html, body { margin: 0; padding: 0; width: 1000px; height: 420px; overflow: hidden; background: #0d121f; }
svg { display: block; width: 1000px; height: 420px; }
</style></head>
<body>%s</body>
</html>`, svgStr)

	if err := page.SetContent(doc); err != nil {
		return fmt.Errorf("set content: %w", err)
	}
	_, err = page.Screenshot(playwright.PageScreenshotOptions{
		Path: playwright.String(outPath),
		Type: playwright.ScreenshotTypePng,
	})
	return err
}

func (r *Renderer) renderDiagramSVG(srcPath, outPath string) error {
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", srcPath, err)
	}
	svgStr := xmlDeclRe.ReplaceAllString(string(raw), "")
	return r.renderSVGString(svgStr, outPath)
}

func (r *Renderer) renderSVGString(svgStr, outPath string) error {
	w, h, ok := parseViewBox(svgStr)
	if !ok {
		w, h = 900, 500
	}

	// Target a crisp display width between 860 and 1000 px while keeping aspect ratio.
	displayW := w
	if displayW < 860 {
		displayW = 860
	}
	if displayW > 1000 {
		displayW = 1000
	}
	displayH := displayW * (h / w)

	hasOwnBg := svgHasBackgroundRect(svgStr, w)
	pad := 0
	cardBg := "transparent"
	if !hasOwnBg {
		pad = 24
		if r.Theme == "dark" {
			cardBg = "#0d121f"
		} else {
			cardBg = "#FAF8F2"
		}
	}

	totalW := int(displayW) + pad*2
	totalH := int(displayH) + pad*2

	colorScheme := playwright.ColorSchemeLight
	if r.Theme == "dark" {
		colorScheme = playwright.ColorSchemeDark
	}

	browser, err := r.ensureBrowser()
	if err != nil {
		return err
	}
	page, err := browser.NewPage(playwright.BrowserNewPageOptions{
		Viewport:          &playwright.Size{Width: totalW + 40, Height: totalH + 40},
		DeviceScaleFactor: playwright.Float(2),
		ColorScheme:       colorScheme,
	})
	if err != nil {
		return fmt.Errorf("new page: %w", err)
	}
	defer page.Close()

	doc := fmt.Sprintf(`<!doctype html>
<html data-theme="%s">
<head>
<meta charset="utf-8">
<style>
:root {
  --font-mono: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  --font-sans: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif;
}
html, body {
  margin: 0;
  padding: 0;
  background: %s;
}
#wrap {
  display: inline-block;
  padding: %dpx;
  background: %s;
  border-radius: 12px;
  line-height: 0;
}
#wrap > svg {
  display: block;
  width: %.0fpx;
  height: %.0fpx;
}
</style>
</head>
<body>
<div id="wrap">%s</div>
</body>
</html>`, html.EscapeString(r.Theme), cardBg, pad, cardBg, displayW, displayH, svgStr)

	if err := page.SetContent(doc); err != nil {
		return fmt.Errorf("set content: %w", err)
	}
	el, err := page.QuerySelector("#wrap")
	if err != nil || el == nil {
		return fmt.Errorf("find #wrap element: %w", err)
	}
	_, err = el.Screenshot(playwright.ElementHandleScreenshotOptions{
		Path: playwright.String(outPath),
		Type: playwright.ScreenshotTypePng,
	})
	return err
}

func (r *Renderer) renderChart(task RenderTask, outPath string) error {
	// Validate chart JSON before injecting.
	var check any
	if err := json.Unmarshal([]byte(task.RawContent), &check); err != nil {
		return fmt.Errorf("invalid chart JSON: %w", err)
	}

	isLight := r.Theme != "dark"
	bgColor := "#ffffff"
	textColor := "#141a2e"
	gridColor := "rgba(20, 26, 46, 0.12)"
	if !isLight {
		bgColor = "#0d121f"
		textColor = "#f0f6ff"
		gridColor = "rgba(255, 255, 255, 0.12)"
	}

	browser, err := r.ensureBrowser()
	if err != nil {
		return err
	}
	page, err := browser.NewPage(playwright.BrowserNewPageOptions{
		Viewport:          &playwright.Size{Width: 960, Height: 900},
		DeviceScaleFactor: playwright.Float(2),
	})
	if err != nil {
		return fmt.Errorf("new page: %w", err)
	}
	defer page.Close()

	unitJSON, _ := json.Marshal(task.ChartUnit)
	sortJSON, _ := json.Marshal(task.ChartSort)

	doc := fmt.Sprintf(`<!doctype html>
<html data-theme="%s">
<head>
<meta charset="utf-8">
<script src="https://cdn.jsdelivr.net/npm/chart.js@4.4.7/dist/chart.umd.min.js"></script>
<style>
html, body {
  margin: 0;
  padding: 0;
  background: %s;
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif;
}
#card {
  box-sizing: border-box;
  width: 900px;
  padding: 24px 28px;
  background: %s;
  border-radius: 12px;
}
#chart-box {
  position: relative;
  width: 100%%;
  height: 420px;
}
</style>
</head>
<body>
<div id="card">
  <div id="chart-box">
    <canvas id="chart"></canvas>
  </div>
</div>
<script>
(function() {
  const textColor = %q;
  const gridColor = %q;
  const unit = %s;
  const sortAttr = %s;
  const chartConfig = %s;

  if (typeof Chart === 'undefined') {
    window.__chartError = 'Chart.js failed to load from CDN';
    window.__chartReady = true;
    return;
  }

  chartConfig.options = chartConfig.options || {};
  chartConfig.options.responsive = true;
  chartConfig.options.maintainAspectRatio = false;
  chartConfig.options.animation = false;
  chartConfig.options.devicePixelRatio = 2;

  // Compute height identically to layouts/shortcodes/chart.html
  const barCount = (chartConfig.data && chartConfig.data.labels) ? chartConfig.data.labels.length : 0;
  let chartHeight = 380;
  if (chartConfig.type === 'bar' && chartConfig.options.indexAxis === 'y') {
    chartHeight = Math.max(320, (barCount * 34) + 110);
  }
  document.getElementById('chart-box').style.height = chartHeight + 'px';

  // Apply theme colors
  chartConfig.options.plugins = chartConfig.options.plugins || {};
  if (chartConfig.options.plugins.title) {
    chartConfig.options.plugins.title.color = textColor;
    chartConfig.options.plugins.title.font = Object.assign({ size: 16, weight: 'bold' }, chartConfig.options.plugins.title.font || {});
    chartConfig.options.plugins.title.padding = { bottom: 14 };
  }
  chartConfig.options.plugins.legend = chartConfig.options.plugins.legend || {};
  chartConfig.options.plugins.legend.labels = chartConfig.options.plugins.legend.labels || {};
  chartConfig.options.plugins.legend.labels.color = textColor;

  if (chartConfig.options.plugins.legend.customLegend) {
    const customItems = chartConfig.options.plugins.legend.customLegend;
    chartConfig.options.plugins.legend.labels.generateLabels = function() {
      return customItems.map(function(item) {
        return { text: item.text, fillStyle: item.color, strokeStyle: item.color, lineWidth: 1, hidden: false, fontColor: textColor, color: textColor };
      });
    };
  }

  chartConfig.options.scales = chartConfig.options.scales || {};
  chartConfig.options.scales.x = chartConfig.options.scales.x || {};
  chartConfig.options.scales.y = chartConfig.options.scales.y || {};
  chartConfig.options.scales.x.grace = '15%%';
  for (const scaleId in chartConfig.options.scales) {
    const scale = chartConfig.options.scales[scaleId];
    if (scale && typeof scale === 'object') {
      scale.ticks = scale.ticks || {};
      scale.ticks.color = textColor;
      scale.ticks.font = Object.assign({ size: 13 }, scale.ticks.font || {});
      if (scale.title) {
        scale.title.color = textColor;
        scale.title.font = Object.assign({ size: 13, weight: '600' }, scale.title.font || {});
      }
      scale.grid = scale.grid || {};
      scale.grid.color = gridColor;
    }
  }

  // Sort bars identically to layouts/shortcodes/chart.html
  if (sortAttr !== 'false' && chartConfig.type === 'bar' && chartConfig.data && chartConfig.data.datasets && chartConfig.data.datasets[0]) {
    const dataset = chartConfig.data.datasets[0];
    const label = (dataset.label || '').toLowerCase();
    let sortOrder = 'asc';
    if (label.indexOf('rps') !== -1 || label.indexOf('throughput') !== -1 || sortAttr === 'desc') {
      sortOrder = 'desc';
    }
    if (chartConfig.data.labels && dataset.data && chartConfig.data.labels.length === dataset.data.length) {
      let items = chartConfig.data.labels.map(function(lbl, idx) {
        return {
          label: lbl,
          value: dataset.data[idx],
          backgroundColor: Array.isArray(dataset.backgroundColor) ? dataset.backgroundColor[idx] : dataset.backgroundColor,
          borderColor: Array.isArray(dataset.borderColor) ? dataset.borderColor[idx] : dataset.borderColor
        };
      });
      items.sort(function(a, b) {
        return sortOrder === 'desc' ? (b.value - a.value) : (a.value - b.value);
      });
      chartConfig.data.labels = items.map(i => i.label);
      dataset.data = items.map(i => i.value);
      if (Array.isArray(dataset.backgroundColor)) {
        dataset.backgroundColor = items.map(i => i.backgroundColor);
      }
      if (Array.isArray(dataset.borderColor)) {
        dataset.borderColor = items.map(i => i.borderColor);
      }
    }
  }

  const customLabelPlugin = {
    id: 'customLabelPlugin',
    afterDatasetsDraw: function(chart) {
      if (chart.config.type !== 'bar') return;
      const ctx = chart.ctx;
      chart.data.datasets.forEach(function(dataset, datasetIndex) {
        const meta = chart.getDatasetMeta(datasetIndex);
        meta.data.forEach(function(bar, index) {
          const value = dataset.data[index];
          if (value === undefined || value === null) return;
          if (bar && typeof bar.x === 'number' && chart.isDatasetVisible(datasetIndex)) {
            ctx.fillStyle = textColor;
            ctx.textAlign = 'left';
            ctx.textBaseline = 'middle';
            ctx.font = 'bold 12px -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif';
            let text = value.toLocaleString(undefined, { minimumFractionDigits: 0, maximumFractionDigits: 2 });
            if (unit) {
              text += ' ' + unit;
            } else {
              const lbl = (dataset.label || '').toLowerCase();
              if (lbl.indexOf('bytes') !== -1) text += ' B';
              else if (lbl.indexOf('ns') !== -1) text += ' ns';
            }
            ctx.fillText(text, bar.x + 8, bar.y);
          }
        });
      });
    }
  };

  chartConfig.plugins = chartConfig.plugins || [];
  chartConfig.plugins.push(customLabelPlugin);

  const ctx = document.getElementById('chart');
  new Chart(ctx, chartConfig);
  window.__chartReady = true;
})();
</script>
</body>
</html>`, html.EscapeString(r.Theme), bgColor, bgColor, textColor, gridColor, string(unitJSON), string(sortJSON), task.RawContent)

	if err := page.SetContent(doc, playwright.PageSetContentOptions{
		WaitUntil: playwright.WaitUntilStateNetworkidle,
	}); err != nil {
		return fmt.Errorf("set content: %w", err)
	}
	if _, err := page.WaitForFunction("() => window.__chartReady === true", nil); err != nil {
		return fmt.Errorf("wait for chart: %w", err)
	}
	if chartErr, err := page.Evaluate("() => window.__chartError || ''"); err == nil {
		if msg, ok := chartErr.(string); ok && msg != "" {
			return errors.New(msg)
		}
	}

	el, err := page.QuerySelector("#card")
	if err != nil || el == nil {
		return fmt.Errorf("find #card element: %w", err)
	}
	_, err = el.Screenshot(playwright.ElementHandleScreenshotOptions{
		Path: playwright.String(outPath),
		Type: playwright.ScreenshotTypePng,
	})
	return err
}

func (r *Renderer) renderD2(d2Source, outPath string) error {
	theme := "0"
	if r.Theme == "dark" {
		theme = "200"
	}
	cmd := exec.Command("d2", "--sketch", "--theme", theme, "--pad", "20", "-")
	cmd.Stdin = bytes.NewBufferString(d2Source)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	svgBytes, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("d2 render failed: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}
	return r.renderSVGString(string(svgBytes), outPath)
}
