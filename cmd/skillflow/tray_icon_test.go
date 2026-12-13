package main

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestSelectICOFramePicksBestMatchingDPIFrame(t *testing.T) {
	ico, err := os.ReadFile(filepath.Join("build", "windows", "tray.ico"))
	if err != nil {
		t.Fatalf("read windows tray.ico: %v", err)
	}

	cases := []struct {
		target   int
		expected int
	}{
		{target: 0, expected: 16},
		{target: 16, expected: 16},
		{target: 18, expected: 20},
		{target: 20, expected: 20},
		{target: 24, expected: 24},
		{target: 32, expected: 32},
		{target: 48, expected: 48},
		{target: 64, expected: 64},
		{target: 128, expected: 64},
	}

	for _, tc := range cases {
		frame, w, h, ok := selectICOFrame(ico, tc.target)
		if !ok {
			t.Fatalf("target=%d: expected frame, got ok=false", tc.target)
		}
		if w != tc.expected || h != tc.expected {
			t.Fatalf("target=%d: got %dx%d, want %dx%d", tc.target, w, h, tc.expected, tc.expected)
		}
		img, err := png.Decode(bytes.NewReader(frame))
		if err != nil {
			t.Fatalf("target=%d: frame is not valid PNG: %v", tc.target, err)
		}
		if img.Bounds().Dx() != tc.expected || img.Bounds().Dy() != tc.expected {
			t.Fatalf("target=%d: decoded PNG %dx%d, want %dx%d", tc.target, img.Bounds().Dx(), img.Bounds().Dy(), tc.expected, tc.expected)
		}
	}
}

func TestSelectICOFrameRejectsInvalidInput(t *testing.T) {
	if _, _, _, ok := selectICOFrame(nil, 16); ok {
		t.Fatal("expected nil bytes to fail")
	}
	if _, _, _, ok := selectICOFrame([]byte("not-an-ico"), 16); ok {
		t.Fatal("expected invalid header to fail")
	}
}

func TestDarwinTrayTemplatePNGIsValidMonochromeTemplate(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("build", "darwin", "tray_template.png"))
	if err != nil {
		t.Fatalf("read darwin tray_template.png: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode darwin tray_template.png: %v", err)
	}
	b := img.Bounds()
	if b.Dx() < 36 || b.Dy() < 36 || b.Dx() != b.Dy() {
		t.Fatalf("expected square Retina template >= 36x36, got %dx%d", b.Dx(), b.Dy())
	}

	visiblePixels := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			if a > 0 {
				visiblePixels++
				if r != 0 || g != 0 || bl != 0 {
					t.Fatalf("template icon pixel (%d,%d) must be pure black monochrome, got rgba=(%d,%d,%d,%d)", x, y, r>>8, g>>8, bl>>8, a>>8)
				}
			}
		}
	}
	if visiblePixels == 0 {
		t.Fatal("darwin tray_template.png has no visible pixels")
	}
}

func TestAppIconAssetsExistAndAreValid(t *testing.T) {
	// 1. Master appicon.png (1024x1024)
	appIconBytes, err := os.ReadFile(filepath.Join("build", "appicon.png"))
	if err != nil {
		t.Fatalf("read build/appicon.png: %v", err)
	}
	appImg, err := png.Decode(bytes.NewReader(appIconBytes))
	if err != nil {
		t.Fatalf("decode build/appicon.png: %v", err)
	}
	if appImg.Bounds().Dx() != 1024 || appImg.Bounds().Dy() != 1024 {
		t.Fatalf("build/appicon.png must be 1024x1024, got %dx%d", appImg.Bounds().Dx(), appImg.Bounds().Dy())
	}

	// 2. macOS iconfile.icns header & total length
	icnsBytes, err := os.ReadFile(filepath.Join("build", "darwin", "iconfile.icns"))
	if err != nil {
		t.Fatalf("read build/darwin/iconfile.icns: %v", err)
	}
	if len(icnsBytes) < 16 || string(icnsBytes[0:4]) != "icns" {
		t.Fatalf("invalid icns header")
	}
	if int(binary.BigEndian.Uint32(icnsBytes[4:8])) != len(icnsBytes) {
		t.Fatalf("icns length mismatch: header=%d actual=%d", binary.BigEndian.Uint32(icnsBytes[4:8]), len(icnsBytes))
	}

	// 3. Windows app icon.ico includes 256x256 and 16x16 PNG frames
	winAppICO, err := os.ReadFile(filepath.Join("build", "windows", "icon.ico"))
	if err != nil {
		t.Fatalf("read build/windows/icon.ico: %v", err)
	}
	for _, sz := range []int{16, 32, 48, 256} {
		frame, w, h, ok := selectICOFrame(winAppICO, sz)
		if !ok || w != sz || h != sz {
			t.Fatalf("build/windows/icon.ico missing %dx%d frame (got ok=%v %dx%d)", sz, sz, ok, w, h)
		}
		if _, err := png.Decode(bytes.NewReader(frame)); err != nil {
			t.Fatalf("build/windows/icon.ico %dx%d frame invalid PNG: %v", sz, sz, err)
		}
	}

	// 4. Frontend wordmark icon & web favicon
	for _, tc := range []struct {
		path string
		size int
	}{
		{filepath.Join("frontend", "src", "assets", "branding", "skillflow-wordmark-icon.png"), 256},
		{filepath.Join("frontend", "public", "favicon.png"), 64},
	} {
		b, err := os.ReadFile(tc.path)
		if err != nil {
			t.Fatalf("read %s: %v", tc.path, err)
		}
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatalf("decode %s: %v", tc.path, err)
		}
		if img.Bounds().Dx() != tc.size || img.Bounds().Dy() != tc.size {
			t.Fatalf("%s must be %dx%d, got %dx%d", tc.path, tc.size, tc.size, img.Bounds().Dx(), img.Bounds().Dy())
		}
	}
}
