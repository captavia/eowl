package eowlhttp

import (
	"bytes"
	"encoding"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	"github.com/captavia/eowl"
)

// Binder defines how eowlhttp decodes typed structs from *http.Request.
type Binder interface {
	BindPath(r *http.Request, paramFn func(*http.Request, string) string, dst any) error
	BindQuery(r *http.Request, query url.Values, dst any) error
	BindHeader(r *http.Request, dst any) error
	BindJSON(r *http.Request, dst any) error
	BindForm(r *http.Request, maxMemory int64, dst any) error
	BindFile(r *http.Request, maxMemory int64, dst any) error
}

type bindSource uint8

const (
	sourcePath bindSource = iota + 1
	sourceQuery
	sourceHeader
	sourceForm
)

func (s bindSource) String() string {
	switch s {
	case sourcePath:
		return "path"
	case sourceQuery:
		return "query"
	case sourceHeader:
		return "header"
	case sourceForm:
		return "form"
	default:
		return "bind"
	}
}

func (s bindSource) tagPriority() []string {
	switch s {
	case sourcePath:
		return []string{"path", "uri", "param"}
	case sourceQuery:
		return []string{"query", "form"}
	case sourceHeader:
		return []string{"header"}
	case sourceForm:
		return []string{"form"}
	default:
		return nil
	}
}

type fieldKind uint8

const (
	fkReflect fieldKind = iota
	fkString
	fkBool
	fkInt
	fkInt8
	fkInt16
	fkInt32
	fkInt64
	fkUint
	fkUint8
	fkUint16
	fkUint32
	fkUint64
	fkFloat32
	fkFloat64
	fkBytes
	fkStringSlice
	fkIntSlice
	fkFileHeader
	fkFileHeaderSlice
)

type fieldSpec struct {
	index        []int
	offset       uintptr
	kind         fieldKind
	isPtr        bool
	useReflect   bool
	name         string
	canonicalHdr string
}

type cachedStruct struct {
	fields        []fieldSpec
	hasSliceField bool
}

var (
	pathCache   sync.Map // reflect.Type -> *cachedStruct
	queryCache  sync.Map
	headerCache sync.Map
	formCache   sync.Map

	textUnmarshalerType = reflect.TypeOf((*encoding.TextUnmarshaler)(nil)).Elem()
	fileHeaderPtrType   = reflect.TypeOf((*multipart.FileHeader)(nil))
	fileHeaderSliceType = reflect.TypeOf(([]*multipart.FileHeader)(nil))

	jsonBufPool = sync.Pool{
		New: func() any {
			return bytes.NewBuffer(make([]byte, 0, 512))
		},
	}
)

const maxPooledJSONBufCap = 64 << 10

func cacheFor(source bindSource) *sync.Map {
	switch source {
	case sourcePath:
		return &pathCache
	case sourceQuery:
		return &queryCache
	case sourceHeader:
		return &headerCache
	case sourceForm:
		return &formCache
	default:
		return &queryCache
	}
}

func getCachedStruct(t reflect.Type, source bindSource) (*cachedStruct, error) {
	if t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return nil, fmt.Errorf("%s bind target must be a struct, got %s", source, t.Kind())
	}

	cache := cacheFor(source)
	if cached, ok := cache.Load(t); ok {
		return cached.(*cachedStruct), nil
	}

	cs := &cachedStruct{}
	collectFields(t, nil, 0, false, source, cs)

	actual, _ := cache.LoadOrStore(t, cs)
	return actual.(*cachedStruct), nil
}

func collectFields(t reflect.Type, prefix []int, baseOffset uintptr, viaPtr bool, source bindSource, cs *cachedStruct) {
	tags := source.tagPriority()
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}

		idx := make([]int, len(prefix)+1)
		copy(idx, prefix)
		idx[len(prefix)] = i

		name, skip := resolveTagName(sf, tags)
		if skip {
			continue
		}

		ft := sf.Type
		elemType := ft
		isPtr := ft.Kind() == reflect.Ptr
		if isPtr {
			elemType = ft.Elem()
		}

		if sf.Anonymous && elemType.Kind() == reflect.Struct && !implementsTextUnmarshaler(ft) {
			hasExplicitTag := false
			for _, tk := range tags {
				if _, ok := sf.Tag.Lookup(tk); ok {
					hasExplicitTag = true
					break
				}
			}
			if !hasExplicitTag {
				nextOffset := baseOffset + sf.Offset
				nextViaPtr := viaPtr || isPtr
				if nextViaPtr {
					nextOffset = 0
				}
				collectFields(elemType, idx, nextOffset, nextViaPtr, source, cs)
				continue
			}
		}

		if name == "" {
			name = sf.Name
		}

		spec := fieldSpec{
			index:      idx,
			offset:     baseOffset + sf.Offset,
			name:       name,
			isPtr:      isPtr,
			useReflect: viaPtr,
		}
		if source == sourceHeader {
			spec.canonicalHdr = textproto.CanonicalMIMEHeaderKey(name)
		}

		if !spec.useReflect {
			spec.kind = classifyField(ft)
			if spec.kind == fkReflect {
				spec.useReflect = true
			}
		}

		if ft.Kind() == reflect.Slice && ft.Elem().Kind() != reflect.Uint8 {
			cs.hasSliceField = true
		}

		cs.fields = append(cs.fields, spec)
	}
}

func classifyField(ft reflect.Type) fieldKind {
	if ft == fileHeaderPtrType {
		return fkFileHeader
	}
	if ft == fileHeaderSliceType {
		return fkFileHeaderSlice
	}
	if implementsTextUnmarshaler(ft) {
		return fkReflect
	}
	if ft.Kind() == reflect.Ptr {
		ft = ft.Elem()
		if implementsTextUnmarshaler(ft) {
			return fkReflect
		}
	}
	switch ft.Kind() {
	case reflect.String:
		return fkString
	case reflect.Bool:
		return fkBool
	case reflect.Int:
		return fkInt
	case reflect.Int8:
		return fkInt8
	case reflect.Int16:
		return fkInt16
	case reflect.Int32:
		return fkInt32
	case reflect.Int64:
		return fkInt64
	case reflect.Uint:
		return fkUint
	case reflect.Uint8:
		return fkUint8
	case reflect.Uint16:
		return fkUint16
	case reflect.Uint32:
		return fkUint32
	case reflect.Uint64:
		return fkUint64
	case reflect.Float32:
		return fkFloat32
	case reflect.Float64:
		return fkFloat64
	case reflect.Slice:
		switch ft.Elem().Kind() {
		case reflect.Uint8:
			return fkBytes
		case reflect.String:
			return fkStringSlice
		case reflect.Int:
			return fkIntSlice
		}
	}
	return fkReflect
}

func resolveTagName(sf reflect.StructField, tags []string) (name string, skip bool) {
	for _, tk := range tags {
		raw, ok := sf.Tag.Lookup(tk)
		if !ok {
			continue
		}
		if raw == "-" {
			return "", true
		}
		if comma := strings.IndexByte(raw, ','); comma >= 0 {
			raw = raw[:comma]
		}
		if raw == "-" {
			return "", true
		}
		return raw, false
	}
	return "", false
}

func implementsTextUnmarshaler(t reflect.Type) bool {
	if t.Implements(textUnmarshalerType) {
		return true
	}
	if t.Kind() != reflect.Ptr && reflect.PtrTo(t).Implements(textUnmarshalerType) {
		return true
	}
	return false
}

type fastBinder struct{}

var defaultFastBinder Binder = fastBinder{}

func (fastBinder) BindPath(r *http.Request, paramFn func(*http.Request, string) string, dst any) error {
	rv, root, basePtr, err := derefStruct(dst, "path")
	if err != nil {
		return err
	}
	cs, err := getCachedStruct(rv.Elem().Type(), sourcePath)
	if err != nil {
		return &eowl.ExtractError{Status: http.StatusBadRequest, Source: "path", Err: err}
	}
	for i := range cs.fields {
		f := &cs.fields[i]
		var raw string
		if paramFn != nil {
			raw = paramFn(r, f.name)
		} else {
			raw = r.PathValue(f.name)
		}
		if raw == "" {
			continue
		}
		if err := assignField(root, basePtr, f, raw, nil); err != nil {
			return &eowl.ExtractError{Status: http.StatusBadRequest, Source: "path", Err: fmt.Errorf("field %q: %w", f.name, err)}
		}
	}
	return nil
}

func (fastBinder) BindQuery(_ *http.Request, query url.Values, dst any) error {
	if len(query) == 0 {
		return nil
	}
	return bindURLValues(dst, sourceQuery, query)
}

func (fastBinder) BindHeader(r *http.Request, dst any) error {
	if len(r.Header) == 0 {
		return nil
	}
	rv, root, basePtr, err := derefStruct(dst, "header")
	if err != nil {
		return err
	}
	cs, err := getCachedStruct(rv.Elem().Type(), sourceHeader)
	if err != nil {
		return &eowl.ExtractError{Status: http.StatusBadRequest, Source: "header", Err: err}
	}
	for i := range cs.fields {
		f := &cs.fields[i]
		vals := r.Header[f.canonicalHdr]
		if len(vals) == 0 {
			continue
		}
		if err := assignField(root, basePtr, f, vals[0], vals); err != nil {
			return &eowl.ExtractError{Status: http.StatusBadRequest, Source: "header", Err: fmt.Errorf("field %q: %w", f.name, err)}
		}
	}
	return nil
}

func (fastBinder) BindJSON(r *http.Request, dst any) error {
	if r.Body == nil || r.Body == http.NoBody {
		return eowl.ErrEmptyBody
	}
	buf := jsonBufPool.Get().(*bytes.Buffer)
	buf.Reset()
	if _, err := buf.ReadFrom(r.Body); err != nil {
		if buf.Cap() <= maxPooledJSONBufCap {
			jsonBufPool.Put(buf)
		}
		return err
	}
	if buf.Len() == 0 {
		if buf.Cap() <= maxPooledJSONBufCap {
			jsonBufPool.Put(buf)
		}
		return eowl.ErrEmptyBody
	}
	err := json.Unmarshal(buf.Bytes(), dst)
	if buf.Cap() <= maxPooledJSONBufCap {
		jsonBufPool.Put(buf)
	}
	return err
}

func (fastBinder) BindForm(r *http.Request, maxMemory int64, dst any) error {
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(maxMemory); err != nil {
			return &eowl.ExtractError{Status: http.StatusBadRequest, Source: "form", Err: err}
		}
		return bindMultipart(dst, r.MultipartForm)
	}

	if r.Body == nil || r.Body == http.NoBody {
		return nil
	}
	limit := maxMemory
	if limit <= 0 {
		limit = 32 << 20
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		return &eowl.ExtractError{Status: http.StatusBadRequest, Source: "form", Err: err}
	}
	if int64(len(raw)) > limit {
		return &eowl.ExtractError{Status: http.StatusRequestEntityTooLarge, Source: "form", Err: fmt.Errorf("form body exceeds %d bytes", limit)}
	}
	vals, err := url.ParseQuery(string(raw))
	if err != nil {
		return &eowl.ExtractError{Status: http.StatusBadRequest, Source: "form", Err: err}
	}
	return bindURLValues(dst, sourceForm, vals)
}

func (b fastBinder) BindFile(r *http.Request, maxMemory int64, dst any) error {
	return b.BindForm(r, maxMemory, dst)
}

func derefStruct(dst any, source string) (reflect.Value, reflect.Value, unsafe.Pointer, error) {
	rv := reflect.ValueOf(dst)
	if rv.Kind() != reflect.Ptr || rv.IsNil() {
		return reflect.Value{}, reflect.Value{}, nil, &eowl.ExtractError{
			Status: http.StatusBadRequest,
			Source: source,
			Err:    fmt.Errorf("destination must be a non-nil pointer"),
		}
	}
	elem := rv.Elem()
	if elem.Kind() == reflect.Struct {
		return rv, elem, elem.Addr().UnsafePointer(), nil
	}
	return rv, elem, nil, nil
}

func bindURLValues(dst any, source bindSource, values url.Values) error {
	if len(values) == 0 {
		return nil
	}
	rv, root, basePtr, err := derefStruct(dst, source.String())
	if err != nil {
		return err
	}
	cs, err := getCachedStruct(rv.Elem().Type(), source)
	if err != nil {
		return &eowl.ExtractError{Status: http.StatusBadRequest, Source: source.String(), Err: err}
	}
	for i := range cs.fields {
		f := &cs.fields[i]
		vals, ok := values[f.name]
		if !ok || len(vals) == 0 {
			continue
		}
		if err := assignField(root, basePtr, f, vals[0], vals); err != nil {
			return &eowl.ExtractError{Status: http.StatusBadRequest, Source: source.String(), Err: fmt.Errorf("field %q: %w", f.name, err)}
		}
	}
	return nil
}

func bindMultipart(dst any, mf *multipart.Form) error {
	if mf == nil {
		return nil
	}
	rv, root, basePtr, err := derefStruct(dst, "form")
	if err != nil {
		return err
	}
	cs, err := getCachedStruct(rv.Elem().Type(), sourceForm)
	if err != nil {
		return &eowl.ExtractError{Status: http.StatusBadRequest, Source: "form", Err: err}
	}

	for i := range cs.fields {
		f := &cs.fields[i]
		if f.kind == fkFileHeader && !f.useReflect && basePtr != nil {
			if files := mf.File[f.name]; len(files) > 0 {
				ptr := unsafe.Add(basePtr, f.offset)
				*(**multipart.FileHeader)(ptr) = files[0]
			}
			continue
		}
		if f.kind == fkFileHeaderSlice && !f.useReflect && basePtr != nil {
			if files := mf.File[f.name]; len(files) > 0 {
				cp := make([]*multipart.FileHeader, len(files))
				copy(cp, files)
				ptr := unsafe.Add(basePtr, f.offset)
				*(*[]*multipart.FileHeader)(ptr) = cp
			}
			continue
		}
		if f.useReflect {
			ft := fieldTypeAtIndex(rv.Elem().Type(), f.index)
			if ft == fileHeaderPtrType {
				if files := mf.File[f.name]; len(files) > 0 {
					fv := fieldByIndexAlloc(root, f.index)
					fv.Set(reflect.ValueOf(files[0]))
				}
				continue
			}
			if ft == fileHeaderSliceType {
				if files := mf.File[f.name]; len(files) > 0 {
					cp := make([]*multipart.FileHeader, len(files))
					copy(cp, files)
					fv := fieldByIndexAlloc(root, f.index)
					fv.Set(reflect.ValueOf(cp))
				}
				continue
			}
		}

		vals, ok := mf.Value[f.name]
		if !ok || len(vals) == 0 {
			continue
		}
		if err := assignField(root, basePtr, f, vals[0], vals); err != nil {
			return &eowl.ExtractError{Status: http.StatusBadRequest, Source: "form", Err: fmt.Errorf("field %q: %w", f.name, err)}
		}
	}
	return nil
}

func assignField(root reflect.Value, basePtr unsafe.Pointer, f *fieldSpec, first string, all []string) error {
	if !f.useReflect && basePtr != nil {
		ptr := unsafe.Add(basePtr, f.offset)
		if f.isPtr {
			return assignPointerOffset(ptr, f.kind, first)
		}
		return assignScalarOrSliceOffset(ptr, f.kind, first, all)
	}

	fv := fieldByIndexAlloc(root, f.index)
	if len(all) == 0 {
		all = []string{first}
	}
	return setFieldValues(fv, all)
}

func assignPointerOffset(ptr unsafe.Pointer, kind fieldKind, raw string) error {
	switch kind {
	case fkString:
		v := raw
		*(**string)(ptr) = &v
	case fkBool:
		var v bool
		if raw != "" {
			b, err := strconv.ParseBool(raw)
			if err != nil {
				return err
			}
			v = b
		}
		*(**bool)(ptr) = &v
	case fkInt:
		var v int
		if raw != "" {
			n, err := strconv.ParseInt(raw, 10, strconv.IntSize)
			if err != nil {
				return err
			}
			v = int(n)
		}
		*(**int)(ptr) = &v
	case fkInt8:
		var v int8
		if raw != "" {
			n, err := strconv.ParseInt(raw, 10, 8)
			if err != nil {
				return err
			}
			v = int8(n)
		}
		*(**int8)(ptr) = &v
	case fkInt16:
		var v int16
		if raw != "" {
			n, err := strconv.ParseInt(raw, 10, 16)
			if err != nil {
				return err
			}
			v = int16(n)
		}
		*(**int16)(ptr) = &v
	case fkInt32:
		var v int32
		if raw != "" {
			n, err := strconv.ParseInt(raw, 10, 32)
			if err != nil {
				return err
			}
			v = int32(n)
		}
		*(**int32)(ptr) = &v
	case fkInt64:
		var v int64
		if raw != "" {
			n, err := strconv.ParseInt(raw, 10, 64)
			if err != nil {
				return err
			}
			v = n
		}
		*(**int64)(ptr) = &v
	case fkUint:
		var v uint
		if raw != "" {
			n, err := strconv.ParseUint(raw, 10, strconv.IntSize)
			if err != nil {
				return err
			}
			v = uint(n)
		}
		*(**uint)(ptr) = &v
	case fkUint8:
		var v uint8
		if raw != "" {
			n, err := strconv.ParseUint(raw, 10, 8)
			if err != nil {
				return err
			}
			v = uint8(n)
		}
		*(**uint8)(ptr) = &v
	case fkUint16:
		var v uint16
		if raw != "" {
			n, err := strconv.ParseUint(raw, 10, 16)
			if err != nil {
				return err
			}
			v = uint16(n)
		}
		*(**uint16)(ptr) = &v
	case fkUint32:
		var v uint32
		if raw != "" {
			n, err := strconv.ParseUint(raw, 10, 32)
			if err != nil {
				return err
			}
			v = uint32(n)
		}
		*(**uint32)(ptr) = &v
	case fkUint64:
		var v uint64
		if raw != "" {
			n, err := strconv.ParseUint(raw, 10, 64)
			if err != nil {
				return err
			}
			v = n
		}
		*(**uint64)(ptr) = &v
	case fkFloat32:
		var v float32
		if raw != "" {
			f, err := strconv.ParseFloat(raw, 32)
			if err != nil {
				return err
			}
			v = float32(f)
		}
		*(**float32)(ptr) = &v
	case fkFloat64:
		var v float64
		if raw != "" {
			f, err := strconv.ParseFloat(raw, 64)
			if err != nil {
				return err
			}
			v = f
		}
		*(**float64)(ptr) = &v
	default:
		return fmt.Errorf("unsupported pointer field kind %d", kind)
	}
	return nil
}

func assignScalarOrSliceOffset(ptr unsafe.Pointer, kind fieldKind, raw string, all []string) error {
	switch kind {
	case fkString:
		*(*string)(ptr) = raw
	case fkBool:
		if raw == "" {
			*(*bool)(ptr) = false
			return nil
		}
		b, err := strconv.ParseBool(raw)
		if err != nil {
			return err
		}
		*(*bool)(ptr) = b
	case fkInt:
		if raw == "" {
			*(*int)(ptr) = 0
			return nil
		}
		n, err := strconv.ParseInt(raw, 10, strconv.IntSize)
		if err != nil {
			return err
		}
		*(*int)(ptr) = int(n)
	case fkInt8:
		if raw == "" {
			*(*int8)(ptr) = 0
			return nil
		}
		n, err := strconv.ParseInt(raw, 10, 8)
		if err != nil {
			return err
		}
		*(*int8)(ptr) = int8(n)
	case fkInt16:
		if raw == "" {
			*(*int16)(ptr) = 0
			return nil
		}
		n, err := strconv.ParseInt(raw, 10, 16)
		if err != nil {
			return err
		}
		*(*int16)(ptr) = int16(n)
	case fkInt32:
		if raw == "" {
			*(*int32)(ptr) = 0
			return nil
		}
		n, err := strconv.ParseInt(raw, 10, 32)
		if err != nil {
			return err
		}
		*(*int32)(ptr) = int32(n)
	case fkInt64:
		if raw == "" {
			*(*int64)(ptr) = 0
			return nil
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return err
		}
		*(*int64)(ptr) = n
	case fkUint:
		if raw == "" {
			*(*uint)(ptr) = 0
			return nil
		}
		n, err := strconv.ParseUint(raw, 10, strconv.IntSize)
		if err != nil {
			return err
		}
		*(*uint)(ptr) = uint(n)
	case fkUint8:
		if raw == "" {
			*(*uint8)(ptr) = 0
			return nil
		}
		n, err := strconv.ParseUint(raw, 10, 8)
		if err != nil {
			return err
		}
		*(*uint8)(ptr) = uint8(n)
	case fkUint16:
		if raw == "" {
			*(*uint16)(ptr) = 0
			return nil
		}
		n, err := strconv.ParseUint(raw, 10, 16)
		if err != nil {
			return err
		}
		*(*uint16)(ptr) = uint16(n)
	case fkUint32:
		if raw == "" {
			*(*uint32)(ptr) = 0
			return nil
		}
		n, err := strconv.ParseUint(raw, 10, 32)
		if err != nil {
			return err
		}
		*(*uint32)(ptr) = uint32(n)
	case fkUint64:
		if raw == "" {
			*(*uint64)(ptr) = 0
			return nil
		}
		n, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			return err
		}
		*(*uint64)(ptr) = n
	case fkFloat32:
		if raw == "" {
			*(*float32)(ptr) = 0
			return nil
		}
		f, err := strconv.ParseFloat(raw, 32)
		if err != nil {
			return err
		}
		*(*float32)(ptr) = float32(f)
	case fkFloat64:
		if raw == "" {
			*(*float64)(ptr) = 0
			return nil
		}
		f, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return err
		}
		*(*float64)(ptr) = f
	case fkBytes:
		*(*[]byte)(ptr) = []byte(raw)
	case fkStringSlice:
		if len(all) == 0 {
			*(*[]string)(ptr) = []string{raw}
			return nil
		}
		cp := make([]string, len(all))
		copy(cp, all)
		*(*[]string)(ptr) = cp
	case fkIntSlice:
		if len(all) == 0 {
			all = []string{raw}
		}
		s := make([]int, len(all))
		for i, v := range all {
			if v == "" {
				continue
			}
			n, err := strconv.ParseInt(v, 10, strconv.IntSize)
			if err != nil {
				return err
			}
			s[i] = int(n)
		}
		*(*[]int)(ptr) = s
	default:
		return fmt.Errorf("unsupported scalar/slice kind %d", kind)
	}
	return nil
}

func fieldByIndexAlloc(v reflect.Value, index []int) reflect.Value {
	for _, i := range index {
		if v.Kind() == reflect.Ptr {
			if v.IsNil() {
				v.Set(reflect.New(v.Type().Elem()))
			}
			v = v.Elem()
		}
		v = v.Field(i)
	}
	return v
}

func fieldTypeAtIndex(t reflect.Type, index []int) reflect.Type {
	for _, i := range index {
		if t.Kind() == reflect.Ptr {
			t = t.Elem()
		}
		t = t.Field(i).Type
	}
	return t
}

func setFieldValues(fv reflect.Value, vals []string) error {
	if len(vals) == 0 {
		return nil
	}
	if fv.Kind() == reflect.Slice && fv.Type().Elem().Kind() != reflect.Uint8 {
		slice := reflect.MakeSlice(fv.Type(), len(vals), len(vals))
		for i, raw := range vals {
			if err := setSingleValue(slice.Index(i), raw); err != nil {
				return err
			}
		}
		fv.Set(slice)
		return nil
	}
	return setSingleValue(fv, vals[0])
}

func setSingleValue(v reflect.Value, raw string) error {
	if v.Kind() == reflect.Ptr {
		if v.IsNil() {
			v.Set(reflect.New(v.Type().Elem()))
		}
		if tu, ok := v.Interface().(encoding.TextUnmarshaler); ok {
			return tu.UnmarshalText([]byte(raw))
		}
		return setSingleValue(v.Elem(), raw)
	}
	if v.CanAddr() {
		if tu, ok := v.Addr().Interface().(encoding.TextUnmarshaler); ok {
			return tu.UnmarshalText([]byte(raw))
		}
	}
	switch v.Kind() {
	case reflect.String:
		v.SetString(raw)
		return nil
	case reflect.Bool:
		if raw == "" {
			v.SetBool(false)
			return nil
		}
		b, err := strconv.ParseBool(raw)
		if err != nil {
			return err
		}
		v.SetBool(b)
		return nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if raw == "" {
			v.SetInt(0)
			return nil
		}
		n, err := strconv.ParseInt(raw, 10, v.Type().Bits())
		if err != nil {
			return err
		}
		v.SetInt(n)
		return nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if raw == "" {
			v.SetUint(0)
			return nil
		}
		n, err := strconv.ParseUint(raw, 10, v.Type().Bits())
		if err != nil {
			return err
		}
		v.SetUint(n)
		return nil
	case reflect.Float32, reflect.Float64:
		if raw == "" {
			v.SetFloat(0)
			return nil
		}
		f, err := strconv.ParseFloat(raw, v.Type().Bits())
		if err != nil {
			return err
		}
		v.SetFloat(f)
		return nil
	case reflect.Slice:
		if v.Type().Elem().Kind() == reflect.Uint8 {
			v.SetBytes([]byte(raw))
			return nil
		}
	}
	return fmt.Errorf("unsupported target type %s", v.Type())
}
