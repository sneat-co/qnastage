package dbo4askstage

import (
	"reflect"
	"strings"
	"time"
)

// The sheet's exact hard limit is 1 MiB per document. Its smaller "about"
// 3.1 KB question and 118 KB person figures remain producer-dependent estimates.
// Reserve the maximum document-name bytes, plus its storage-accounting overhead,
// because these record validators do not know the eventual document path.
const recordMaxBytes = 1 << 20
const recordNameReserveBytes = 6*1024 + 16

func validRecordSize(record any) error {
	remaining := recordMaxBytes - recordNameReserveBytes
	if !spendStoredBytes(reflect.ValueOf(record), &remaining) {
		return invalid("record exceeds the document size budget or has an unsupported stored type")
	}
	return nil
}

// spendStoredBytes bounds the plain tagged structs, maps and scalar values in
// QuestionDbo and PersonDbo. It follows Firestore field/document accounting:
// https://firebase.google.com/docs/firestore/storage-size
// https://firebase.google.com/docs/firestore/quotas
// Every field is counted even when omitempty would omit it, so no serializer
// omission behavior can make this underestimate the stored size. It performs
// no serialization or token-format checks, and stops when the budget is spent.
// New unsupported field kinds fail closed until their accounting is defined.
func spendStoredBytes(v reflect.Value, remaining *int) bool {
	if !v.IsValid() {
		return false
	}
	spend := func(n int) bool {
		if n > *remaining {
			return false
		}
		*remaining -= n
		return true
	}
	if v.Type() == reflect.TypeFor[time.Time]() {
		return spend(8)
	}
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return spend(1)
		}
		return spendStoredBytes(v.Elem(), remaining)
	case reflect.String:
		return spend(v.Len()) && spend(1)
	case reflect.Bool:
		return spend(1)
	case reflect.Int, reflect.Int64:
		return spend(8)
	case reflect.Struct:
		if !spend(32) {
			return false
		}
		for i := range v.NumField() {
			field := v.Type().Field(i)
			name, _, _ := strings.Cut(field.Tag.Get("firestore"), ",")
			// These records use explicit, unembedded storage fields. Refuse
			// future shapes whose codec behavior has not been accounted for.
			if !field.IsExported() || field.Anonymous || name == "" || name == "-" {
				return false
			}
			if !spend(len(name)+1) || !spendStoredBytes(v.Field(i), remaining) {
				return false
			}
		}
		return true
	case reflect.Map:
		if v.Type().Key().Kind() != reflect.String || !spend(32) {
			return false
		}
		for iter := v.MapRange(); iter.Next(); {
			if !spendStoredBytes(iter.Key(), remaining) || !spendStoredBytes(iter.Value(), remaining) {
				return false
			}
		}
		return true
	default:
		return false
	}
}
