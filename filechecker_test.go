package filechecker

import (
	"bytes"
	"mime/multipart"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"testing"

	"github.com/h2non/filetype"
)

const (
	formFieldName = "uploadedFile"

	jpgPath  = "assets/nadim.jpg"
	pngPath  = "assets/nadim.png"
	pdfPath  = "assets/nadim.pdf"
	fakePath = "assets/fake.png"
)

// --- helpers ---------------------------------------------------------------

func newFileHeader(tb testing.TB, filename string, content []byte) *multipart.FileHeader {
	tb.Helper()
	return newFileHeaderWithMemory(tb, filename, content, int64(len(content))+1<<20)
}

// newFileHeaderWithMemory builds an uploaded *multipart.FileHeader. A small
// maxMemory forces multipart to spill the file to a temporary file, which is
// useful for exercising the real file-open/close path.
func newFileHeaderWithMemory(tb testing.TB, filename string, content []byte, maxMemory int64) *multipart.FileHeader {
	tb.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	part, err := writer.CreateFormFile(formFieldName, filename)
	if err != nil {
		tb.Fatalf("CreateFormFile(%q): %v", filename, err)
	}
	if _, err = part.Write(content); err != nil {
		tb.Fatalf("write form file: %v", err)
	}
	if err = writer.Close(); err != nil {
		tb.Fatalf("close multipart writer: %v", err)
	}

	reader := multipart.NewReader(&body, writer.Boundary())
	form, err := reader.ReadForm(maxMemory)
	if err != nil {
		tb.Fatalf("ReadForm: %v", err)
	}
	tb.Cleanup(func() { _ = form.RemoveAll() })

	files := form.File[formFieldName]
	if len(files) != 1 {
		tb.Fatalf("got %d uploaded files, want 1", len(files))
	}
	return files[0]
}

func newAssetHeader(tb testing.TB, path string) *multipart.FileHeader {
	tb.Helper()

	content, err := os.ReadFile(path)
	if err != nil {
		tb.Fatalf("read asset %q: %v", path, err)
	}
	return newFileHeader(tb, path, content)
}

func extensionsWith(changes map[string]bool) map[string]bool {
	extensions := map[string]bool{
		ExtArchivePDF: true,
		ExtImgJPG:     true,
		ExtImgPNG:     true,
	}
	for ext, authorised := range changes {
		extensions[normalizeExtension(ext)] = authorised
	}
	return extensions
}

func typesWith(changes map[string]bool) map[string]bool {
	types := map[string]bool{
		TypeIMAGE:   true,
		TypeARCHIVE: true,
	}
	for typ, authorised := range changes {
		types[typ] = authorised
	}
	return types
}

func jpegBytes() []byte {
	return []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00}
}

func pngBytes() []byte {
	return []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
}

func pdfBytes() []byte {
	return []byte("%PDF-1.7\n")
}

func webpBytes() []byte {
	return []byte{'R', 'I', 'F', 'F', 0x00, 0x00, 0x00, 0x00, 'W', 'E', 'B', 'P'}
}

func tarBytes() []byte {
	content := make([]byte, 512)
	copy(content[257:], "ustar")
	return content
}

func zstdBytes() []byte {
	return []byte{0x28, 0xB5, 0x2F, 0xFD, 0x00, 0x00, 0x00, 0x00}
}

func isoBytes() []byte {
	content := make([]byte, 32774)
	copy(content[32769:], "CD001")
	return content
}

func xlsBytes() []byte {
	return []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}
}

func jp2Bytes() []byte {
	return []byte{0x00, 0x00, 0x00, 0x0C, 0x6A, 0x50, 0x20, 0x20, 0x0D, 0x0A, 0x87, 0x0A, 0x00}
}

func machoBytes() []byte {
	return []byte{0xCF, 0xFA, 0xED, 0xFE}
}

func wasmBytes() []byte {
	return []byte{0x00, 0x61, 0x73, 0x6D, 0x01, 0x00, 0x00, 0x00}
}

func mp3Bytes() []byte {
	return []byte{'I', 'D', '3', 0x03}
}

func woffBytes() []byte {
	return []byte{'w', 'O', 'F', 'F', 0x00, 0x01, 0x00, 0x00}
}

func mp4Bytes() []byte {
	return []byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'm', 'p', '4', '2'}
}

// --- constructor -----------------------------------------------------------

func TestNewFileCheckerDefaults(t *testing.T) {
	file := newAssetHeader(t, jpgPath)
	fc := NewFileChecker(file)

	if fc.file != file {
		t.Errorf("file = %p, want %p", fc.file, file)
	}
	if want := extensionsWith(nil); !reflect.DeepEqual(fc.authorisedExtensions, want) {
		t.Errorf("authorisedExtensions = %+v, want %+v", fc.authorisedExtensions, want)
	}
	if want := typesWith(nil); !reflect.DeepEqual(fc.authorisedTypes, want) {
		t.Errorf("authorisedTypes = %+v, want %+v", fc.authorisedTypes, want)
	}

	known := []string{
		ExtAppDEX,
		ExtArchive7Z,
		ExtArchiveMACHO,
		ExtArchivePDF,
		ExtArchiveTAR,
		ExtArchiveZIP,
		ExtAudioMP3,
		ExtDocDOCX,
		ExtFontTTF,
		ExtImgJP2,
		ExtImgPNG,
		ExtImgWEBP,
		ExtVideoMP4,
		"z",   // h2non/filetype reports "Z"
		"zst", // h2non/filetype reports "zst" for Zstandard
	}
	for _, ext := range known {
		if _, found := fc.dictionary[ext]; !found {
			t.Errorf("dictionary is missing %q", ext)
		}
	}
}

func TestGetFileCheckerAlias(t *testing.T) {
	file := newAssetHeader(t, pngPath)

	if got, want := GetFileChecker(file), NewFileChecker(file); !reflect.DeepEqual(got, want) {
		t.Errorf("GetFileChecker() = %+v, want %+v", got, want)
	}
}

// TestDictionaryCoversFiletypeExtensions guards against drift between the
// hard-coded extension list and the matchers actually provided by filetype.
func TestDictionaryCoversFiletypeExtensions(t *testing.T) {
	fc := NewFileChecker(nil)

	var missing []string
	filetype.Types.Range(func(key, _ interface{}) bool {
		ext, ok := key.(string)
		if !ok || ext == "unknown" {
			return true
		}
		if _, found := fc.dictionary[normalizeExtension(ext)]; !found {
			missing = append(missing, ext)
		}
		return true
	})

	if len(missing) > 0 {
		sort.Strings(missing)
		t.Errorf("dictionary is missing filetype extensions: %v", missing)
	}
}

// --- configuration ---------------------------------------------------------

func TestSetFile(t *testing.T) {
	jpg := newAssetHeader(t, jpgPath)
	png := newAssetHeader(t, pngPath)

	fc := NewFileChecker(nil)

	fc.SetFile(jpg)
	if fc.file != jpg {
		t.Fatal("SetFile did not set the file")
	}

	// The existing behaviour is that nil is ignored rather than clearing the
	// file. Keep that contract covered.
	fc.SetFile(nil)
	if fc.file != jpg {
		t.Fatal("SetFile(nil) should not clear the existing file")
	}

	fc.SetFile(png)
	if fc.file != png {
		t.Fatal("SetFile did not replace the file")
	}
}

func TestSetFileEnablesAuthorisation(t *testing.T) {
	fc := NewFileChecker(nil)
	if fc.IsAuthorised() {
		t.Fatal("IsAuthorised() = true before a file was set")
	}

	fc.SetFile(newAssetHeader(t, pngPath))
	if !fc.IsAuthorised() {
		t.Fatal("IsAuthorised() = false after setting a valid png")
	}
}

func TestSetExtensions(t *testing.T) {
	tests := []struct {
		name           string
		extensions     []string
		wantExtensions map[string]bool
		wantTypes      map[string]bool
	}{
		{
			name:           "no extensions",
			wantExtensions: extensionsWith(nil),
			wantTypes:      typesWith(nil),
		},
		{
			name:           "extension whose type is already authorised",
			extensions:     []string{ExtImgWEBP},
			wantExtensions: extensionsWith(map[string]bool{ExtImgWEBP: true}),
			wantTypes:      typesWith(nil),
		},
		{
			name:           "extension adds a new type",
			extensions:     []string{ExtAppDEX},
			wantExtensions: extensionsWith(map[string]bool{ExtAppDEX: true}),
			wantTypes:      typesWith(map[string]bool{TypeAPPLICATION: true}),
		},
		{
			name:           "multiple extensions and types",
			extensions:     []string{ExtArchiveZIP, ExtAudioMP3},
			wantExtensions: extensionsWith(map[string]bool{ExtArchiveZIP: true, ExtAudioMP3: true}),
			wantTypes:      typesWith(map[string]bool{TypeAUDIO: true}),
		},
		{
			name:           "normalises case, dots and whitespace",
			extensions:     []string{" .WeBp "},
			wantExtensions: extensionsWith(map[string]bool{ExtImgWEBP: true}),
			wantTypes:      typesWith(nil),
		},
		{
			name:           "zstd alias",
			extensions:     []string{ExtArchiveZSTD},
			wantExtensions: extensionsWith(map[string]bool{"zst": true}),
			wantTypes:      typesWith(nil),
		},
		{
			name:           "uppercase Z extension",
			extensions:     []string{ExtArchiveZ},
			wantExtensions: extensionsWith(map[string]bool{"z": true}),
			wantTypes:      typesWith(nil),
		},
		{
			name:           "unknown extension is ignored",
			extensions:     []string{"not-an-extension"},
			wantExtensions: extensionsWith(nil),
			wantTypes:      typesWith(nil),
		},
		{
			name:           "duplicates are harmless",
			extensions:     []string{ExtImgWEBP, ExtImgWEBP},
			wantExtensions: extensionsWith(map[string]bool{ExtImgWEBP: true}),
			wantTypes:      typesWith(nil),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fc := NewFileChecker(nil)
			fc.SetExtensions(tt.extensions)

			if !reflect.DeepEqual(fc.authorisedExtensions, tt.wantExtensions) {
				t.Errorf("authorisedExtensions = %+v, want %+v", fc.authorisedExtensions, tt.wantExtensions)
			}
			if !reflect.DeepEqual(fc.authorisedTypes, tt.wantTypes) {
				t.Errorf("authorisedTypes = %+v, want %+v", fc.authorisedTypes, tt.wantTypes)
			}
		})
	}
}

func TestUnsetExtensions(t *testing.T) {
	tests := []struct {
		name           string
		set            []string
		unset          []string
		wantExtensions map[string]bool
		wantTypes      map[string]bool
	}{
		{
			name:           "unsetting one image keeps the image type",
			unset:          []string{ExtImgJPG},
			wantExtensions: extensionsWith(map[string]bool{ExtImgJPG: false}),
			wantTypes:      typesWith(nil),
		},
		{
			name:           "unsetting the only archive drops the archive type",
			unset:          []string{ExtArchivePDF},
			wantExtensions: extensionsWith(map[string]bool{ExtArchivePDF: false}),
			wantTypes:      typesWith(map[string]bool{TypeARCHIVE: false}),
		},
		{
			name:           "unsetting all images drops the image type",
			unset:          []string{ExtImgJPG, ExtImgPNG},
			wantExtensions: extensionsWith(map[string]bool{ExtImgJPG: false, ExtImgPNG: false}),
			wantTypes:      typesWith(map[string]bool{TypeIMAGE: false}),
		},
		{
			name:           "unknown extension is harmless",
			unset:          []string{"not-an-extension"},
			wantExtensions: extensionsWith(map[string]bool{"not-an-extension": false}),
			wantTypes:      typesWith(nil),
		},
		{
			name:           "non-authorised extension is harmless",
			unset:          []string{ExtImgWEBP},
			wantExtensions: extensionsWith(map[string]bool{ExtImgWEBP: false}),
			wantTypes:      typesWith(nil),
		},
		{
			name:           "unsetting twice is idempotent",
			unset:          []string{ExtImgJPG, ExtImgJPG},
			wantExtensions: extensionsWith(map[string]bool{ExtImgJPG: false}),
			wantTypes:      typesWith(nil),
		},
		{
			name:           "set then unset removes the added type",
			set:            []string{ExtAudioMP3},
			unset:          []string{ExtAudioMP3},
			wantExtensions: extensionsWith(map[string]bool{ExtAudioMP3: false}),
			wantTypes:      typesWith(map[string]bool{TypeAUDIO: false}),
		},
		{
			name:           "normalises case and dots",
			unset:          []string{".JPG"},
			wantExtensions: extensionsWith(map[string]bool{ExtImgJPG: false}),
			wantTypes:      typesWith(nil),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fc := NewFileChecker(nil)
			fc.SetExtensions(tt.set)
			fc.UnsetExtensions(tt.unset)

			if !reflect.DeepEqual(fc.authorisedExtensions, tt.wantExtensions) {
				t.Errorf("authorisedExtensions = %+v, want %+v", fc.authorisedExtensions, tt.wantExtensions)
			}
			if !reflect.DeepEqual(fc.authorisedTypes, tt.wantTypes) {
				t.Errorf("authorisedTypes = %+v, want %+v", fc.authorisedTypes, tt.wantTypes)
			}
		})
	}
}

func TestFileCheckerZeroValueDoesNotPanic(t *testing.T) {
	fc := &FileChecker{}

	fc.SetExtensions([]string{ExtImgPNG})
	fc.UnsetExtensions([]string{ExtImgPNG})

	if fc.IsAuthorised() {
		t.Fatal("a zero-value FileChecker has no file and must not authorise it")
	}
}

// --- authorisation checks --------------------------------------------------

func TestIsAuthorisedAssets(t *testing.T) {
	tests := []struct {
		name string
		path string
		want bool
	}{
		{"jpeg", jpgPath, true},
		{"png", pngPath, true},
		{"pdf", pdfPath, true},
		{"fake png", fakePath, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fc := NewFileChecker(newAssetHeader(t, tt.path))
			if got := fc.IsAuthorised(); got != tt.want {
				t.Errorf("IsAuthorised() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsAuthorised(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		content  []byte
		set      []string
		unset    []string
		want     bool
	}{
		{
			name:     "jpeg default",
			filename: "photo.jpg",
			content:  jpegBytes(),
			want:     true,
		},
		{
			name:     "png default",
			filename: "photo.png",
			content:  pngBytes(),
			want:     true,
		},
		{
			name:     "pdf default",
			filename: "doc.pdf",
			content:  pdfBytes(),
			want:     true,
		},
		{
			name:     "unknown content",
			filename: "fake.png",
			content:  []byte("definitely not a png"),
			want:     false,
		},
		{
			name:     "empty file",
			filename: "empty.png",
			content:  nil,
			want:     false,
		},
		{
			name:     "webp is not authorised by default",
			filename: "photo.webp",
			content:  webpBytes(),
			want:     false,
		},
		{
			name:     "webp can be authorised",
			filename: "photo.webp",
			content:  webpBytes(),
			set:      []string{ExtImgWEBP},
			want:     true,
		},
		{
			name:     "webp extension is normalised",
			filename: "photo.webp",
			content:  webpBytes(),
			set:      []string{".WeBp"},
			want:     true,
		},
		{
			name:     "unsetting jpeg denies it",
			filename: "photo.jpg",
			content:  jpegBytes(),
			unset:    []string{ExtImgJPG},
			want:     false,
		},
		{
			name:     "tar needs more than the old 261-byte buffer",
			filename: "archive.tar",
			content:  tarBytes(),
			set:      []string{ExtArchiveTAR},
			want:     true,
		},
		{
			name:     "zstd alias matches the type reported by filetype",
			filename: "archive.zst",
			content:  zstdBytes(),
			set:      []string{ExtArchiveZSTD},
			want:     true,
		},
		{
			name:     "iso needs a large sniff buffer",
			filename: "image.iso",
			content:  isoBytes(),
			set:      []string{ExtArchiveISO},
			want:     true,
		},
		{
			name:     "jpeg 2000 is supported",
			filename: "image.jp2",
			content:  jp2Bytes(),
			set:      []string{ExtImgJP2},
			want:     true,
		},
		{
			name:     "mach-o is supported",
			filename: "binary.macho",
			content:  machoBytes(),
			set:      []string{ExtArchiveMACHO},
			want:     true,
		},
		{
			name:     "truncated jpeg",
			filename: "photo.jpg",
			content:  jpegBytes()[:2],
			want:     false,
		},
		{
			name:     "minimal but complete jpeg",
			filename: "photo.jpg",
			content:  jpegBytes()[:3],
			want:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fc := NewFileChecker(newFileHeader(t, tt.filename, tt.content))
			fc.SetExtensions(tt.set)
			fc.UnsetExtensions(tt.unset)

			if got := fc.IsAuthorised(); got != tt.want {
				t.Errorf("IsAuthorised() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsAuthorisedNilFile(t *testing.T) {
	if NewFileChecker(nil).IsAuthorised() {
		t.Fatal("IsAuthorised() = true with a nil file")
	}

	var fc *FileChecker
	if fc.IsAuthorised() {
		t.Fatal("IsAuthorised() = true on a nil receiver")
	}
}

func TestIsAuthorisedCanBeCalledRepeatedly(t *testing.T) {
	fc := NewFileChecker(newAssetHeader(t, pngPath))

	for i := 0; i < 3; i++ {
		if !fc.IsAuthorised() {
			t.Fatalf("call %d: IsAuthorised() = false, want true", i)
		}
	}
}

func TestIsAuthorisedDoesNotLeakFileDescriptors(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("test relies on /proc/self/fd")
	}

	// A tiny maxMemory forces multipart to use a temporary file, so Open()
	// returns a real file descriptor that must be closed by IsAuthorised.
	file := newFileHeaderWithMemory(t, "photo.jpg", jpegBytes(), 1)
	fc := NewFileChecker(file)

	before := countOpenFDs(t)
	for i := 0; i < 50; i++ {
		if !fc.IsAuthorised() {
			t.Fatal("expected the jpeg to be authorised")
		}
	}
	runtime.GC()
	after := countOpenFDs(t)

	if after > before+5 {
		t.Fatalf("file descriptors leaked: before=%d after=%d", before, after)
	}
}

func countOpenFDs(t *testing.T) int {
	t.Helper()

	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatalf("read /proc/self/fd: %v", err)
	}
	return len(entries)
}

func TestIsAuthorisedWhenFileCannotBeOpened(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)

	// A tiny maxMemory forces multipart to write the upload to a temp file.
	file := newFileHeaderWithMemory(t, "photo.jpg", jpegBytes(), 1)

	// Remove the backing file so Open() fails, simulating a temp file that
	// disappeared between upload parsing and validation.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read temp dir: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("expected multipart to create a temp file")
	}
	for _, entry := range entries {
		if err := os.Remove(filepath.Join(dir, entry.Name())); err != nil {
			t.Fatalf("remove temp file: %v", err)
		}
	}

	if NewFileChecker(file).IsAuthorised() {
		t.Fatal("IsAuthorised() = true when the backing file cannot be opened")
	}
}

func TestIsAuthorisedWhenReadFails(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a directory can be opened but not read on Unix")
	}

	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)

	file := newFileHeaderWithMemory(t, "photo.jpg", jpegBytes(), 1)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read temp dir: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("expected multipart to create a temp file")
	}

	// Replace the temp file with a directory: Open succeeds, Read fails.
	path := filepath.Join(dir, entries[0].Name())
	if err := os.Remove(path); err != nil {
		t.Fatalf("remove temp file: %v", err)
	}
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatalf("create directory in place of temp file: %v", err)
	}

	if NewFileChecker(file).IsAuthorised() {
		t.Fatal("IsAuthorised() = true when the file cannot be read")
	}
}

// TestIsAuthorisedRequiresAuthorisedType documents the defensive consistency
// check between authorisedExtensions and authorisedTypes.
func TestIsAuthorisedRequiresAuthorisedType(t *testing.T) {
	fc := &FileChecker{
		file:                 newFileHeader(t, "photo.jpg", jpegBytes()),
		authorisedExtensions: map[string]bool{ExtImgJPG: true},
		authorisedTypes:      map[string]bool{},
		dictionary:           map[string]string{ExtImgJPG: TypeIMAGE},
	}

	if fc.IsAuthorised() {
		t.Fatal("IsAuthorised() = true with an inconsistent type configuration")
	}
}

func TestIsTypeAuthorised(t *testing.T) {
	tests := []struct {
		name            string
		authorisedTypes map[string]bool
		header          []byte
		want            bool
	}{
		{
			name:            "jpeg image authorised",
			authorisedTypes: map[string]bool{TypeIMAGE: true},
			header:          jpegBytes(),
			want:            true,
		},
		{
			name:            "png image authorised",
			authorisedTypes: map[string]bool{TypeIMAGE: true},
			header:          pngBytes(),
			want:            true,
		},
		{
			name:            "pdf archive authorised",
			authorisedTypes: map[string]bool{TypeARCHIVE: true},
			header:          pdfBytes(),
			want:            true,
		},
		{
			name:            "zip archive authorised",
			authorisedTypes: map[string]bool{TypeARCHIVE: true},
			header:          []byte{'P', 'K', 0x03, 0x04},
			want:            true,
		},
		{
			name:            "xls document authorised",
			authorisedTypes: map[string]bool{TypeDOCUMENTS: true},
			header:          xlsBytes(),
			want:            true,
		},
		{
			name:            "wasm application authorised",
			authorisedTypes: map[string]bool{TypeAPPLICATION: true},
			header:          wasmBytes(),
			want:            true,
		},
		{
			name:            "mp3 audio authorised",
			authorisedTypes: map[string]bool{TypeAUDIO: true},
			header:          mp3Bytes(),
			want:            true,
		},
		{
			name:            "woff font authorised",
			authorisedTypes: map[string]bool{TypeFONT: true},
			header:          woffBytes(),
			want:            true,
		},
		{
			name:            "mp4 video authorised",
			authorisedTypes: map[string]bool{TypeVIDEO: true},
			header:          mp4Bytes(),
			want:            true,
		},
		{
			name:            "xls document unauthorised",
			authorisedTypes: map[string]bool{},
			header:          xlsBytes(),
			want:            false,
		},
		{
			name:            "fake png",
			authorisedTypes: map[string]bool{TypeIMAGE: true},
			header:          []byte("not an image"),
			want:            false,
		},
		{
			name:            "empty header",
			authorisedTypes: map[string]bool{TypeIMAGE: true},
			header:          nil,
			want:            false,
		},
		{
			// Regression: a type that is present in the map with value false
			// must not be treated as authorised.
			name:            "type present but false",
			authorisedTypes: map[string]bool{TypeIMAGE: false},
			header:          jpegBytes(),
			want:            false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fc := &FileChecker{authorisedTypes: tt.authorisedTypes}
			if got := fc.isTypeAuthorised(tt.header); got != tt.want {
				t.Errorf("isTypeAuthorised() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsTypeAuthorisedDoesNotPanicOnArbitraryHeaders(t *testing.T) {
	headers := [][]byte{
		nil,
		{},
		{0x00},
		{0xFF},
		bytes.Repeat([]byte{0xFF}, 4),
		bytes.Repeat([]byte{0x00}, 100),
		bytes.Repeat([]byte{'P', 'K', 0x03, 0x04}, 100),
	}
	authorisedTypes := map[string]bool{
		TypeAPPLICATION: true,
		TypeARCHIVE:     true,
		TypeAUDIO:       true,
		TypeDOCUMENTS:   true,
		TypeFONT:        true,
		TypeIMAGE:       true,
		TypeVIDEO:       true,
	}

	for i, header := range headers {
		func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					t.Fatalf("header %d panicked: %v", i, recovered)
				}
			}()
			(&FileChecker{authorisedTypes: authorisedTypes}).isTypeAuthorised(header)
		}()
	}
}

func FuzzIsTypeAuthorised(f *testing.F) {
	f.Add([]byte{0xFF, 0xD8, 0xFF})
	f.Add([]byte{0x89, 0x50, 0x4E, 0x47})
	f.Add([]byte{'P', 'K', 0x03, 0x04})
	f.Add([]byte("%PDF-"))

	authorisedTypes := map[string]bool{
		TypeAPPLICATION: true,
		TypeARCHIVE:     true,
		TypeAUDIO:       true,
		TypeDOCUMENTS:   true,
		TypeFONT:        true,
		TypeIMAGE:       true,
		TypeVIDEO:       true,
	}

	f.Fuzz(func(t *testing.T, header []byte) {
		(&FileChecker{authorisedTypes: authorisedTypes}).isTypeAuthorised(header)
	})
}

// --- extension normalisation ----------------------------------------------

func TestNormalizeExtension(t *testing.T) {
	tests := map[string]string{
		"":       "",
		"png":    "png",
		"PNG":    "png",
		".PNG":   "png",
		" .Png ": "png",
		"..JPG":  "jpg",
		"zstd":   "zst",
		"ZSTD":   "zst",
		"Z":      "z",
		"tar":    "tar",
	}

	for input, want := range tests {
		if got := normalizeExtension(input); got != want {
			t.Errorf("normalizeExtension(%q) = %q, want %q", input, got, want)
		}
	}
}

// --- benchmarks ------------------------------------------------------------

func BenchmarkIsAuthorised(b *testing.B) {
	fc := NewFileChecker(newFileHeader(b, "photo.png", pngBytes()))

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !fc.IsAuthorised() {
			b.Fatal("expected the png to be authorised")
		}
	}
}
