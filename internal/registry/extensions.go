package registry

// extensionActions are API actions that the stock WHMCS Admin API does not
// have. Each one is provided by a small file installed on the WHMCS server
// (see extensions/whmcs/), so it is only callable where that file is present;
// on any other server WHMCS answers "Invalid Action" and the call fails cleanly.
//
// They are hand-maintained, unlike generatedActions, and every one must appear
// in classification.go.
var extensionActions = []Action{
	{
		Name:     "GetInvoicePdf",
		Category: "Extensions",
		Summary:  "Returns an invoice as a PDF, base64 encoded (needs extensions/whmcs/includes/api/getinvoicepdf.php on the WHMCS server)",
		Params: []Param{
			{Name: "invoiceid", Type: TypeInt, Required: true, Description: "The ID of the invoice to render."},
		},
		Response: []Param{
			{Name: "pdf", Type: TypeString, Description: "The PDF file, base64 encoded."},
			{Name: "filename", Type: TypeString, Description: "The file name WHMCS would give the download."},
		},
	},
}

// IsExtension reports whether the action comes from a server-side extension
// rather than from the stock WHMCS API.
func IsExtension(name string) bool {
	for _, a := range extensionActions {
		if equalFold(a.Name, name) {
			return true
		}
	}
	return false
}
