package tools

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func pdfData(body string) map[string]any {
	return map[string]any{"pdf": base64.StdEncoding.EncodeToString([]byte(body))}
}

func TestSaveInvoicePdfWritesFixedName(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "out")
	res, err := saveInvoicePdf(Deps{DownloadDir: dir}, pdfData("%PDF-1.4 test"), Args{"invoice_id": float64(7)})
	if err != nil {
		t.Fatal(err)
	}
	got := res.(map[string]any)
	want := filepath.Join(dir, "invoice-7.pdf")
	if got["path"] != want {
		t.Fatalf("path = %v, want %s", got["path"], want)
	}
	info, err := os.Stat(want)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", info.Mode().Perm())
	}
	left, _ := filepath.Glob(filepath.Join(dir, ".invoice-*.tmp"))
	if len(left) != 0 {
		t.Errorf("temporary files left behind: %v", left)
	}
}

func TestSaveInvoicePdfRefusals(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]struct {
		deps Deps
		data map[string]any
		args Args
		want string
	}{
		"no directory":  {Deps{}, pdfData("%PDF-1"), Args{"invoice_id": 1}, "WHMCS_MCP_DOWNLOAD_DIR"},
		"not a pdf":     {Deps{DownloadDir: dir}, pdfData("<html>"), Args{"invoice_id": 1}, "not a PDF"},
		"no pdf field":  {Deps{DownloadDir: dir}, map[string]any{}, Args{"invoice_id": 1}, "no pdf field"},
		"bad base64":    {Deps{DownloadDir: dir}, map[string]any{"pdf": "%%%"}, Args{"invoice_id": 1}, "base64"},
		"bad invoiceid": {Deps{DownloadDir: dir}, pdfData("%PDF-1"), Args{"invoice_id": 0}, "invoice_id"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := saveInvoicePdf(c.deps, c.data, c.args)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want it to mention %q", err, c.want)
			}
		})
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("a refused call wrote files: %v", entries)
	}
}
