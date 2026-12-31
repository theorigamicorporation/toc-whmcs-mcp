package registry

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/theorigamicorporation/toc-whmcs-mcp/internal/errs"
)

// WHMCS reads a few request parameters as PHP arrays, and its invoice line
// items are the case that matters: an invoice cannot be given more than the
// lines a client could pass as a single scalar. The API takes them form
// encoded, either as name[0], name[1] (a list), as name[<line id>] (a map from
// an existing line to a replacement), or as a numbered name (itemdescription1,
// itemdescription2) on CreateInvoice.
//
// Everything else stays scalar-only. A list on an arbitrary parameter is a way
// to send a request the registry cannot check, so this table is the whole list
// of places where one is accepted, and it is deliberately small.

type collectionKind int

const (
	kindList collectionKind = iota + 1
	kindMap
)

// maxCollection caps one list, map or run of numbered parameters, so a single
// call cannot build an invoice of unbounded size.
const maxCollection = 100

// collections lists the parameters that accept a list or a map, per action.
var collections = map[string]map[string]collectionKind{
	"UpdateInvoice": {
		"newitemdescription": kindList,
		"newitemamount":      kindList,
		"newitemtaxed":       kindList,
		"deletelineids":      kindList,
		"itemdescription":    kindMap,
		"itemamount":         kindMap,
		"itemtaxed":          kindMap,
	},
}

// numbered lists the parameters whose documented name ends in "x" for "an
// integer to add several", per action. They are sent as itemdescription1,
// itemdescription2 and so on.
var numbered = map[string][]string{
	"CreateInvoice": {"itemdescription", "itemamount", "itemtaxed"},
}

func collectionKindOf(action, param string) (collectionKind, bool) {
	k, ok := collections[action][strings.ToLower(param)]
	return k, ok
}

// numberedParam resolves a key such as itemdescription3 to the documented
// template parameter itemdescriptionx, and returns the canonical key to send.
func numberedParam(a Action, key string) (Param, string, bool) {
	lower := strings.ToLower(key)
	for _, base := range numbered[a.Name] {
		if !strings.HasPrefix(lower, base) {
			continue
		}
		digits := lower[len(base):]
		n, err := strconv.Atoi(digits)
		if err != nil || n < 1 || n > maxCollection || strconv.Itoa(n) != digits {
			continue
		}
		if p, ok := a.Param(base + "x"); ok && !p.Deprecated {
			return p, base + digits, true
		}
	}
	return Param{}, "", false
}

// encodeCollection turns a JSON list or object into form values for p. Each
// element is checked against the parameter's declared type exactly as a scalar
// would be.
func encodeCollection(a Action, p Param, kind collectionKind, raw any, out map[string]string) error {
	invalid := func(format string, v ...any) error {
		return errs.New(errs.CodeInvalidParams,
			"parameter %q of action %s "+format, append([]any{p.Name, a.Name}, v...)...)
	}
	switch v := raw.(type) {
	case []any:
		if kind != kindList {
			return invalid("must be an object mapping a line item id to a value, got a list")
		}
		if len(v) > maxCollection {
			return invalid("accepts at most %d entries, got %d", maxCollection, len(v))
		}
		for i, e := range v {
			s, err := encode(a, p, e)
			if err != nil {
				return err
			}
			out[fmt.Sprintf("%s[%d]", p.Name, i)] = s
		}
	case map[string]any:
		if kind != kindMap {
			return invalid("must be a list, got an object")
		}
		if len(v) > maxCollection {
			return invalid("accepts at most %d entries, got %d", maxCollection, len(v))
		}
		for id, e := range v {
			if n, err := strconv.ParseInt(id, 10, 64); err != nil || n < 1 || strconv.FormatInt(n, 10) != id {
				return invalid("has the key %q, which is not a line item id (a whole number from 1)", id)
			}
			s, err := encode(a, p, e)
			if err != nil {
				return err
			}
			out[fmt.Sprintf("%s[%s]", p.Name, id)] = s
		}
	}
	return nil
}
