# WHMCS server-side extensions

The stock WHMCS Admin API cannot return an invoice PDF. This folder holds the
one file that adds it. It is optional: without it every other tool works, and
`whmcs_invoice_pdf` answers that the action is not available.

## GetInvoicePdf

1. Copy `includes/api/getinvoicepdf.php` to `includes/api/getinvoicepdf.php`
   under the WHMCS root. Read the file first: it is short and only reads.
2. In the admin area, open Configuration > System Settings > Manage API
   Credentials (or the role used by the MCP credential) and allow the
   `GetInvoicePdf` action for that role only.
3. On the MCP server set `WHMCS_MCP_DOWNLOAD_DIR` to a folder it may write to.
4. Call `whmcs_invoice_pdf` with an `invoice_id`. The file is saved as
   `invoice-<id>.pdf` (mode 0600) and the tool returns the path, size and
   SHA-256.

The file was written against the WHMCS `Invoice` class that the admin
"Download PDF" button uses. Test it once on the target server before relying on
it: WHMCS does not publish this interface, so a major upgrade can change it.

Deleting transactions and choosing an invoice number are also missing from the
stock API. They are deliberately not provided here: both change the books, and
that belongs in the WHMCS admin with its own audit trail.
