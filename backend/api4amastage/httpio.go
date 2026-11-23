package api4amastage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"github.com/sneat-co/amastage/backend/facade4amastage"
	"github.com/sneat-co/sneat-go-core/apicore"
	"github.com/sneat-co/sneat-go-core/apicore/verify"
	"github.com/sneat-co/sneat-go-core/sneatauth"
)

// MaxBodyBytes caps a request body. The largest valid body is a 300-character
// question and a 40-character name sent entirely as \uXXXX surrogate pairs
// (3,600 + 480 bytes) plus the code, the IDs and the keys (under 300 bytes).
const MaxBodyBytes = 6 << 10

// MaxPlanBodyBytes caps create_show's and edit_show's bodies: a 5,000-byte
// agenda sent entirely as \u00XX escapes is 30,000 bytes, a 100-byte title
// 600, the channel's two 100-byte fields 1,200, and the IDs and keys under
// 500.
const MaxPlanBodyBytes = 40 << 10

// cachePolicy is a response's caching: the browser's Cache-Control and, when
// cdnSeconds > 0, how long Cloudflare keeps it (CDN-Cache-Control, which
// Cloudflare follows and leaves Cache-Control to the browser).
type cachePolicy struct {
	browser    string
	cdnSeconds int
}

var (
	// perUser is every signed-in answer and every refusal but an unknown code's.
	perUser = cachePolicy{browser: "private, no-store"}
	// publicNoStore is a public answer no cache keeps: "not yet" (S2, S3) and
	// a public route's refusals other than an unknown code.
	publicNoStore = cachePolicy{browser: "no-store"}
	// publicText is a list or page answer: Cloudflare 60 s, browsers
	// no-store (S4, "Who caches what"); also an unknown code's 404 ("By
	// show state": 60 s).
	publicText = cachePolicy{browser: "no-store", cdnSeconds: 60}
)

// liveCache is live's caching: browsers max-age=0, Cloudflare for the state's
// period (Appendix P, "By show state").
func liveCache(seconds int) cachePolicy {
	return cachePolicy{browser: "public, max-age=0", cdnSeconds: seconds}
}

func writeJSON(w http.ResponseWriter, status int, cache cachePolicy, body any) {
	b, _ := json.Marshal(body) // the answers are plain structs, maps and slices: Marshal cannot fail
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Cache-Control", cache.browser)
	if cache.cdnSeconds > 0 {
		h.Set("CDN-Cache-Control", "public, max-age="+strconv.Itoa(cache.cdnSeconds))
	}
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

// decodeBody reads one JSON object of the route's fields: at most
// MaxBodyBytes, sent as application/json, an object (not null, an array or
// a value), every key spelled exactly as a field of into (encoding/json
// would also match "Code" or "\u017fubmissions", by Unicode folding), no key
// twice, nothing after it.
func decodeBody(w http.ResponseWriter, r *http.Request, into any) error {
	return decodeBodyMax(w, r, into, MaxBodyBytes)
}

// decodeBodyMax is decodeBody with the cap max.
func decodeBodyMax(w http.ResponseWriter, r *http.Request, into any, max int64) error {
	if r.ContentLength > max {
		return errBodyTooLarge
	}
	if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
		return fmt.Errorf("%w: the body must be sent as application/json", errBadBody)
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, max))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return errBodyTooLarge
		}
		return fmt.Errorf("%w: %v", errBadBody, err)
	}
	if err := oneObject(b, fieldNames(reflect.TypeOf(into).Elem())); err != nil {
		return fmt.Errorf("%w: %v", errBadBody, err)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return fmt.Errorf("%w: %v", errBadBody, err)
	}
	return nil
}

// fieldNames are the JSON names of a body struct's fields, with their types.
func fieldNames(t reflect.Type) map[string]reflect.Type {
	names := make(map[string]reflect.Type, t.NumField())
	for i := range t.NumField() {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		names[name] = t.Field(i).Type
	}
	return names
}

// oneObject checks that b is exactly one JSON object whose keys are each one
// of fields, byte for byte, none twice, and nothing after it. Nested structs
// and struct elements of arrays and slices receive the same checks. The body
// decoder validates the types of the remaining values.
func oneObject(b []byte, fields map[string]reflect.Type) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if tok != json.Delim('{') {
		return errors.New("the body is not an object")
	}
	keys := map[string]bool{}
	for dec.More() {
		if tok, err = dec.Token(); err != nil {
			return err
		}
		key := tok.(string)
		ft, ok := fields[key]
		if !ok {
			return fmt.Errorf("the key %q is not a field", key)
		}
		if keys[key] {
			return fmt.Errorf("the key %q is given twice", key)
		}
		keys[key] = true
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return err
		}
		if err := checkObjectValue(value, ft); err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
	}
	if _, err := dec.Token(); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		if err == nil {
			err = errors.New("data after the object")
		}
		return err
	}
	return nil
}

func checkObjectValue(value json.RawMessage, fieldType reflect.Type) error {
	if fieldType.Kind() == reflect.Pointer {
		fieldType = fieldType.Elem()
	}
	switch fieldType.Kind() {
	case reflect.Struct:
		if string(value) != "null" && isJSONObject(fieldType) {
			return oneObject(value, fieldNames(fieldType))
		}
	case reflect.Array, reflect.Slice:
		elementType := fieldType.Elem()
		if !isJSONObject(elementType) {
			return nil
		}
		var elements []json.RawMessage
		if err := json.Unmarshal(value, &elements); err != nil {
			return err
		}
		fields := fieldNames(elementType)
		for index, element := range elements {
			if err := oneObject(element, fields); err != nil {
				return fmt.Errorf("element %d: %w", index, err)
			}
		}
	}
	return nil
}

func isJSONObject(t reflect.Type) bool {
	// Types with custom JSON decoding can use a scalar, such as time.Time.
	return t.Kind() == reflect.Struct && !reflect.PointerTo(t).Implements(reflect.TypeFor[json.Unmarshaler]())
}

// signedInOptions has VerifyRequest check the origin and the token only; the
// body's cap is decodeBody's (it also holds for a body without a length).
var signedInOptions = verify.Request(verify.AuthenticationRequired(true), verify.MaximumContentLength(-1))

// caller is the signed-in person: the user ID of the token the host's
// verifier accepted (apicore.VerifyRequest). Nothing in a body names the
// caller.
func caller(w http.ResponseWriter, r *http.Request) (*http.Request, facade4amastage.Caller, error) {
	if apicore.GetAuthTokenFromHttpRequest == nil {
		return r, facade4amastage.Caller{}, errNoVerifier
	}
	ctx, err := apicore.VerifyRequest(w, r, signedInOptions)
	if err != nil {
		return r, facade4amastage.Caller{}, err
	}
	token := sneatauth.AuthTokenFromContext(ctx)
	if token == nil || token.UID == "" {
		return r, facade4amastage.Caller{}, facade4amastage.ErrUnauthenticated
	}
	return r.WithContext(ctx), facade4amastage.Caller{UserID: token.UID}, nil
}

// checkRequestID bounds a request ID the step does not need (the staff
// commands, the vote, the withdrawal): optional, at most MaxRequestIDBytes.
func checkRequestID(id string) error {
	if len(id) > facade4amastage.MaxRequestIDBytes {
		return fmt.Errorf("%w: requestID is at most %d bytes", facade4amastage.ErrBadRequest, facade4amastage.MaxRequestIDBytes)
	}
	return nil
}

// number is a version or a page number in a path: 0, or 1 to 9 digits
// without a leading zero, so one value has one address.
var number = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})$`)

func pathNumber(r *http.Request, name string) (int, error) {
	s := r.PathValue(name)
	if !number.MatchString(s) {
		return 0, errNoRoute
	}
	return strconv.Atoi(s)
}
