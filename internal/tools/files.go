package tools

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"

	"github.com/theorigamicorporation/toc-whmcs-mcp/internal/errs"
)

// maxPDFBytes bounds a saved invoice. An invoice is a few tens of kilobytes;
// anything near this is not an invoice.
const maxPDFBytes = 16 << 20

// saveInvoicePdf writes the PDF from a GetInvoicePdf response to the download
// directory and returns where it went.
//
// The file name is built here from the validated invoice number, never taken
// from the caller or from the WHMCS response, so a prompt-injected argument
// cannot choose a path. The directory is the operator's setting. The bytes are
// checked to be a PDF before anything is written, and the file is written
// privately (0600) through a temporary file, so a reader never sees half of it.
func saveInvoicePdf(d Deps, data map[string]any, args Args) (any, error) {
	if d.DownloadDir == "" {
		return nil, errs.New(errs.CodeInvalidParams,
			"no download directory is configured; set WHMCS_MCP_DOWNLOAD_DIR to a folder this server may write to")
	}
	id, ok := args.Int("invoice_id")
	if !ok || id < 1 {
		return nil, errs.New(errs.CodeInvalidParams, "invoice_id is required and must be 1 or greater")
	}

	encoded, _ := data["pdf"].(string)
	if encoded == "" {
		return nil, errs.New(errs.CodeInvalidResponse, "WHMCS returned no pdf field for invoice %d", id)
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, errs.Wrap(err, errs.CodeInvalidResponse, "the pdf field for invoice %d is not valid base64", id)
	}
	if len(raw) > maxPDFBytes {
		return nil, errs.New(errs.CodeResponseTooLarge, "the PDF for invoice %d is %d bytes, over the %d byte limit", id, len(raw), maxPDFBytes)
	}
	if !bytes.HasPrefix(raw, []byte("%PDF-")) {
		return nil, errs.New(errs.CodeInvalidResponse, "WHMCS returned something that is not a PDF for invoice %d", id)
	}

	if err := os.MkdirAll(d.DownloadDir, 0o700); err != nil {
		return nil, errs.Wrap(err, errs.CodeInternal, "create the download directory")
	}
	final := filepath.Join(d.DownloadDir, fmt.Sprintf("invoice-%d.pdf", id))
	tmp, err := os.CreateTemp(d.DownloadDir, ".invoice-*.tmp")
	if err != nil {
		return nil, errs.Wrap(err, errs.CodeInternal, "create a temporary file in the download directory")
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return nil, errs.Wrap(err, errs.CodeInternal, "write the PDF")
	}
	if err := tmp.Close(); err != nil {
		return nil, errs.Wrap(err, errs.CodeInternal, "write the PDF")
	}
	if err := os.Chmod(tmp.Name(), 0o600); err != nil {
		return nil, errs.Wrap(err, errs.CodeInternal, "set permissions on the PDF")
	}
	if err := os.Rename(tmp.Name(), final); err != nil {
		return nil, errs.Wrap(err, errs.CodeInternal, "move the PDF into place")
	}

	sum := sha256.Sum256(raw)
	return map[string]any{
		"path":   final,
		"bytes":  len(raw),
		"sha256": hex.EncodeToString(sum[:]),
	}, nil
}
