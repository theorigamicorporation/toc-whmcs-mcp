package registry

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/theorigamicorporation/toc-whmcs-mcp/internal/errs"
)

func TestEveryActionIsClassified(t *testing.T) {
	// The runtime fallback treats an unclassified action as a write. That is
	// the safe direction, but it should never be reached: docgen fails
	// generation on an unclassified action. This test makes the committed
	// registry prove it, without needing the network.
	for _, a := range All() {
		if !Classified(a.Name) {
			t.Errorf("action %s has no entry in the classification table", a.Name)
		}
	}
}

func TestKnownDangerousActionsAreClassifiedDestructive(t *testing.T) {
	// A pinned list of the actions whose misclassification would be worst. If
	// someone downgrades one of these, this test is the tripwire.
	dangerous := []string{
		"DeleteClient", "CloseClient", "DeleteOrder", "CancelOrder",
		"ModuleTerminate", "ModuleSuspend", "ModuleCreate", "ModuleChangePw",
		"AddInvoicePayment", "CapturePayment", "AddCredit", "ApplyCredit",
		"AddTransaction", "GenInvoices",
		"DomainRegister", "DomainRenew", "DomainTransfer", "DomainRelease",
		"DeleteTicket", "AddTicketReply", "SendEmail", "SendQuote",
		"ResetPassword", "DeleteUserClient", "UpdateUserPermissions",
		"SetConfigurationValue", "UpdateModuleConfiguration",
	}
	for _, name := range dangerous {
		if got := Classify(name); got != ClassDestructive {
			t.Errorf("Classify(%s) = %s, want %s", name, got, ClassDestructive)
		}
	}
}

func TestCredentialActionsAreBlocked(t *testing.T) {
	// These return or mint credentials. No profile and no configuration may
	// enable them; Resolve must refuse before validation or policy runs.
	for _, name := range []string{
		"GetClientPassword", "DecryptPassword", "EncryptPassword",
		"CreateSsoToken", "CreateOAuthCredential", "UpdateOAuthCredential",
		"ValidateLogin",
	} {
		if got := Classify(name); got != ClassBlocked {
			t.Errorf("Classify(%s) = %s, want %s", name, got, ClassBlocked)
		}
		if _, err := Resolve(name); err == nil {
			t.Errorf("Resolve(%s) succeeded, want a forbidden error", name)
		} else if code := errs.Coded(err).Code; code != errs.CodeForbidden {
			t.Errorf("Resolve(%s) code = %s, want %s", name, code, errs.CodeForbidden)
		}
	}
}

func TestUnclassifiedDefaultsToWrite(t *testing.T) {
	if got := Classify("SomeActionTheVendorAddedYesterday"); got != ClassWrite {
		t.Errorf("Classify(unknown) = %s, want %s (never read)", got, ClassWrite)
	}
}

func TestLookupIsCaseInsensitive(t *testing.T) {
	for _, name := range []string{"GetClients", "getclients", "GETCLIENTS", " GetClients "} {
		a, ok := Lookup(name)
		if !ok {
			t.Fatalf("Lookup(%q) failed", name)
		}
		if a.Name != "GetClients" {
			t.Errorf("Lookup(%q).Name = %s, want GetClients", name, a.Name)
		}
	}
}

func TestResolveUnknownAction(t *testing.T) {
	_, err := Resolve("DefinitelyNotAnAction")
	if err == nil {
		t.Fatal("Resolve of an unknown action succeeded")
	}
	if code := errs.Coded(err).Code; code != errs.CodeUnknownAction {
		t.Errorf("code = %s, want %s", code, errs.CodeUnknownAction)
	}
}

func TestRegistryCoverage(t *testing.T) {
	if Count() < 150 {
		t.Errorf("registry has %d actions, expected at least 150", Count())
	}
	if got := len(Categories()); got != 17 {
		t.Errorf("registry has %d categories (16 vendor plus Extensions), want 17", got)
	}
	if n := len(ByCategory("client")); n == 0 {
		t.Error("ByCategory is not case-insensitive")
	}
}

func mustAction(t *testing.T, name string) Action {
	t.Helper()
	a, ok := Lookup(name)
	if !ok {
		t.Fatalf("action %s not in registry", name)
	}
	return a
}

func TestValidateRejectsUnknownParameter(t *testing.T) {
	a := mustAction(t, "AddClient")
	// A misspelling must be an error, not a silently dropped field. Silently
	// dropping is how a filtered query becomes an unfiltered one.
	_, err := Validate(a, map[string]any{"first_name": "Ada"})
	if err == nil {
		t.Fatal("unknown parameter accepted")
	}
	e := errs.Coded(err)
	if e.Code != errs.CodeInvalidParams {
		t.Fatalf("code = %s, want %s", e.Code, errs.CodeInvalidParams)
	}
	accepted, _ := e.Details["accepted_parameters"].([]string)
	if len(accepted) == 0 {
		t.Error("error details do not list the accepted parameter names")
	}
	found := false
	for _, n := range accepted {
		if n == "firstname" {
			found = true
		}
		if n == "cardnum" {
			t.Error("deprecated parameter offered as an accepted alternative")
		}
	}
	if !found {
		t.Error("the correct spelling was not offered in the error details")
	}
}

func TestValidateRejectsDeprecatedParameter(t *testing.T) {
	a := mustAction(t, "AddClient")
	for _, name := range []string{"cardnum", "cvv", "expdate"} {
		_, err := Validate(a, map[string]any{name: "4111111111111111"})
		if err == nil {
			t.Errorf("deprecated parameter %s accepted", name)
			continue
		}
		if !strings.Contains(err.Error(), "deprecated") {
			t.Errorf("error for %s does not explain the deprecation: %v", name, err)
		}
	}
}

func TestValidateRequiresRequiredParameters(t *testing.T) {
	a := mustAction(t, "AddClient")
	_, err := Validate(a, map[string]any{"firstname": "Ada", "lastname": "Lovelace"})
	if err == nil {
		t.Fatal("missing required parameters accepted")
	}
	if code := errs.Coded(err).Code; code != errs.CodeInvalidParams {
		t.Errorf("code = %s, want %s", code, errs.CodeInvalidParams)
	}
}

func TestValidateIdentifierBounds(t *testing.T) {
	a := mustAction(t, "GetInvoice")
	for _, bad := range []any{0, -1, 1.5, "abc", "0"} {
		if _, err := Validate(a, map[string]any{"invoiceid": bad}); err == nil {
			t.Errorf("invoiceid = %v accepted, want rejection", bad)
		}
	}
	v, err := Validate(a, map[string]any{"invoiceid": 42})
	if err != nil {
		t.Fatalf("valid invoiceid rejected: %v", err)
	}
	if got := v.Get("invoiceid"); got != "42" {
		t.Errorf("encoded invoiceid = %q, want 42", got)
	}
}

func TestValidateCoercesJSONNumbers(t *testing.T) {
	a := mustAction(t, "GetInvoice")
	// JSON decodes every number to float64. An integral float64 is an integer.
	v, err := Validate(a, map[string]any{"invoiceid": float64(7)})
	if err != nil {
		t.Fatalf("integral float64 rejected: %v", err)
	}
	if got := v.Get("invoiceid"); got != "7" {
		t.Errorf("encoded = %q, want 7", got)
	}
	if _, err := Validate(a, map[string]any{"invoiceid": 7.5}); err == nil {
		t.Error("fractional identifier accepted")
	}
}

func TestValidateBooleanEncoding(t *testing.T) {
	a := mustAction(t, "AddClient")
	args := requiredArgs(t, a)
	args["noemail"] = true
	v, err := Validate(a, args)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if got := v.Get("noemail"); got != "1" {
		t.Errorf("noemail = %q, want 1", got)
	}
}

func TestValidateBoundsStringLength(t *testing.T) {
	a := mustAction(t, "AddClient")
	args := requiredArgs(t, a)
	args["notes"] = strings.Repeat("x", MaxStringLen+1)
	if _, err := Validate(a, args); err == nil {
		t.Fatal("oversized string accepted")
	}
}

func TestValidateRejectsStructuredValues(t *testing.T) {
	a := mustAction(t, "AddClient")
	args := requiredArgs(t, a)
	args["notes"] = map[string]any{"nested": true}
	if _, err := Validate(a, args); err == nil {
		t.Fatal("structured value accepted for a string parameter")
	}
}

func TestValidateHappyPath(t *testing.T) {
	a := mustAction(t, "AddClient")
	v, err := Validate(a, requiredArgs(t, a))
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if v.Get("action") != "" {
		t.Error("Validate emitted an action parameter; the client owns that")
	}
	if v.Get("firstname") == "" {
		t.Error("required value not encoded")
	}
}

func TestDescribeOmitsDeprecatedParameters(t *testing.T) {
	a := mustAction(t, "AddClient")
	d := Describe(a)
	params, _ := d["parameters"].([]map[string]any)
	if len(params) == 0 {
		t.Fatal("Describe returned no parameters")
	}
	for _, p := range params {
		if p["name"] == "cardnum" {
			t.Error("Describe advertised a deprecated parameter the server will refuse")
		}
	}
	if d["classification"] != string(ClassWrite) {
		t.Errorf("classification = %v, want %s", d["classification"], ClassWrite)
	}
}

func TestErrorsAreCoded(t *testing.T) {
	a := mustAction(t, "AddClient")
	_, err := Validate(a, map[string]any{"nope": 1})
	var coded *errs.Error
	if !errors.As(err, &coded) {
		t.Fatalf("validation error is not a coded error: %T", err)
	}
	if coded.Retryable {
		t.Error("a validation error is marked retryable; retrying cannot help")
	}
}

// requiredArgs builds a minimal valid argument set for an action.
func requiredArgs(t *testing.T, a Action) map[string]any {
	t.Helper()
	args := map[string]any{}
	for _, p := range a.Params {
		if !p.Required || p.Deprecated {
			continue
		}
		switch p.Type {
		case TypeInt:
			args[p.Name] = 1
		case TypeFloat:
			args[p.Name] = 1.0
		case TypeBool:
			args[p.Name] = false
		default:
			args[p.Name] = "x"
		}
	}
	return args
}

func TestValidateInvoiceLineItemLists(t *testing.T) {
	a := mustAction(t, "UpdateInvoice")
	v, err := Validate(a, map[string]any{
		"invoiceid":          2623,
		"newitemdescription": []any{"Setup", "Training"},
		"newitemamount":      []any{3000, 600.5},
		"newitemtaxed":       []any{true, false},
	})
	if err != nil {
		t.Fatalf("valid line item lists rejected: %v", err)
	}
	if got := v.Get("invoiceid"); got != "2623" {
		t.Errorf("invoiceid = %q, want 2623", got)
	}
	for key, want := range map[string][]string{
		"newitemdescription[]": {"Setup", "Training"},
		"newitemamount[]":      {"3000", "600.5"},
		"newitemtaxed[]":       {"1", "0"},
	} {
		if got := v[key]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %v, want %v", key, got, want)
		}
	}
}

func TestValidateListKeepsItsOrderPastTen(t *testing.T) {
	// url.Values.Encode sorts keys, so an indexed name (x[0], x[1], x[10], x[2])
	// would arrive in text order and WHMCS would store invoice lines shuffled.
	// A repeated name keeps the order of its values.
	a := mustAction(t, "UpdateInvoice")
	var want []string
	list := make([]any, 25)
	for i := range list {
		want = append(want, fmt.Sprintf("line %02d", i+1))
		list[i] = want[i]
	}
	v, err := Validate(a, map[string]any{"invoiceid": 1, "newitemdescription": list})
	if err != nil {
		t.Fatal(err)
	}
	if got := v["newitemdescription[]"]; !reflect.DeepEqual(got, want) {
		t.Errorf("order lost: %v", got)
	}
	if encoded := v.Encode(); !strings.Contains(encoded, "newitemdescription%5B%5D=line+01&newitemdescription%5B%5D=line+02") {
		t.Errorf("encoded form is not in order: %s", encoded)
	}
}

func TestValidateInvoiceLineItemMapKeyedByLineID(t *testing.T) {
	a := mustAction(t, "UpdateInvoice")
	v, err := Validate(a, map[string]any{
		"invoiceid":       7,
		"itemdescription": map[string]any{"31": "New text"},
		"itemamount":      map[string]any{"31": 12.5},
		"itemtaxed":       map[string]any{"31": true},
	})
	if err != nil {
		t.Fatalf("line item map rejected: %v", err)
	}
	if v.Get("itemdescription[31]") != "New text" || v.Get("itemamount[31]") != "12.5" || v.Get("itemtaxed[31]") != "1" {
		t.Errorf("unexpected form values: %v", v)
	}
	for _, bad := range []string{"0", "-1", "abc", "01", ""} {
		if _, err := Validate(a, map[string]any{"invoiceid": 7, "itemdescription": map[string]any{bad: "x"}}); err == nil {
			t.Errorf("line item key %q accepted", bad)
		}
	}
}

func TestValidateCreateInvoiceNumberedLines(t *testing.T) {
	a := mustAction(t, "CreateInvoice")
	v, err := Validate(a, map[string]any{
		"userid":           301,
		"itemdescription1": "First",
		"itemamount1":      100,
		"itemtaxed1":       true,
		"ItemDescription2": "Second",
		"itemamount2":      0,
	})
	if err != nil {
		t.Fatalf("numbered lines rejected: %v", err)
	}
	for key, want := range map[string]string{
		"itemdescription1": "First", "itemamount1": "100", "itemtaxed1": "1",
		"itemdescription2": "Second", "itemamount2": "0",
	} {
		if got := v.Get(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	for _, bad := range []string{"itemdescription0", "itemdescription01", "itemdescription101", "itemdescription-1", "itemdescription1x", "itemdescription"} {
		if _, err := Validate(a, map[string]any{"userid": 301, bad: "x"}); err == nil {
			t.Errorf("parameter %q accepted", bad)
		}
	}
	// The numbered form belongs to CreateInvoice only.
	if _, err := Validate(mustAction(t, "UpdateInvoice"), map[string]any{"invoiceid": 1, "itemdescription1": "x"}); err == nil {
		t.Error("numbered parameter accepted on UpdateInvoice")
	}
}

func TestValidateStillRefusesCollectionsElsewhere(t *testing.T) {
	// A list on any parameter outside the invoice line items is a request the
	// registry cannot check, so it must stay an error.
	if _, err := Validate(mustAction(t, "AddClient"), map[string]any{"firstname": []any{"Ada"}}); err == nil {
		t.Error("list accepted on AddClient")
	}
	if _, err := Validate(mustAction(t, "UpdateInvoice"), map[string]any{"invoiceid": []any{1}}); err == nil {
		t.Error("list accepted for invoiceid")
	}
	if _, err := Validate(mustAction(t, "UpdateInvoice"), map[string]any{"invoiceid": 1, "notes": map[string]any{"1": "x"}}); err == nil {
		t.Error("object accepted for notes")
	}
	// List versus object must match the parameter's kind.
	a := mustAction(t, "UpdateInvoice")
	if _, err := Validate(a, map[string]any{"invoiceid": 1, "newitemdescription": map[string]any{"1": "x"}}); err == nil {
		t.Error("object accepted for a list parameter")
	}
	if _, err := Validate(a, map[string]any{"invoiceid": 1, "itemdescription": []any{"x"}}); err == nil {
		t.Error("list accepted for a map parameter")
	}
}

func TestValidateCollectionLimitsAndTypes(t *testing.T) {
	a := mustAction(t, "UpdateInvoice")
	big := make([]any, maxCollection+1)
	for i := range big {
		big[i] = "x"
	}
	if _, err := Validate(a, map[string]any{"invoiceid": 1, "newitemdescription": big}); err == nil {
		t.Error("oversized list accepted")
	}
	if _, err := Validate(a, map[string]any{"invoiceid": 1, "newitemamount": []any{"abc"}}); err == nil {
		t.Error("non-numeric amount accepted")
	}
	if _, err := Validate(a, map[string]any{"invoiceid": 1, "newitemdescription": []any{[]any{"nested"}}}); err == nil {
		t.Error("nested list accepted")
	}
}
