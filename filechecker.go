package filechecker

import (
	"io"
	"mime/multipart"
	"strings"

	"github.com/h2non/filetype"
)

// headerSize is the number of leading bytes read to sniff a file's type.
// It is large enough for every matcher supported by h2non/filetype, including
// ISO9660 (which inspects byte 32773) and OOXML documents (which scan roughly
// the first 8 KiB).
const headerSize = 32774

const (
	TypeAPPLICATION = "Application"
	TypeARCHIVE     = "Archive"
	TypeAUDIO       = "Audio"
	TypeDOCUMENTS   = "Documents"
	TypeFONT        = "Font"
	TypeIMAGE       = "Image"
	TypeVIDEO       = "Video"

	ExtAppDEX  = "dex"
	ExtAppDEY  = "dey"
	ExtAppWASM = "wasm"

	ExtArchive7Z     = "7z"
	ExtArchiveZ      = "Z"
	ExtArchiveAR     = "ar"
	ExtArchiveBZ2    = "bz2"
	ExtArchiveCAB    = "cab"
	ExtArchiveCRX    = "crx"
	ExtArchiveDCM    = "dcm"
	ExtArchiveDEB    = "deb"
	ExtArchiveELF    = "elf"
	ExtArchiveEOT    = "eot"
	ExtArchiveEPUB   = "epub"
	ExtArchiveEXE    = "exe"
	ExtArchiveGZ     = "gz"
	ExtArchiveISO    = "iso"
	ExtArchiveLZ     = "lz"
	ExtArchiveMACHO  = "macho"
	ExtArchiveNES    = "nes"
	ExtArchivePDF    = "pdf"
	ExtArchivePS     = "ps"
	ExtArchiveRAR    = "rar"
	ExtArchiveRPM    = "rpm"
	ExtArchiveRTF    = "rtf"
	ExtArchiveSQLITE = "sqlite"
	ExtArchiveSWF    = "swf"
	ExtArchiveTAR    = "tar"
	ExtArchiveXZ     = "xz"
	ExtArchiveZIP    = "zip"
	ExtArchiveZSTD   = "zstd"

	ExtAudioAAC  = "aac"
	ExtAudioAIFF = "aiff"
	ExtAudioAMR  = "amr"
	ExtAudioFLAC = "flac"
	ExtAudioM4A  = "m4a"
	ExtAudioMID  = "mid"
	ExtAudioMP3  = "mp3"
	ExtAudioOGG  = "ogg"
	ExtAudioWAV  = "wav"

	ExtDocDOC  = "doc"
	ExtDocDOCX = "docx"
	ExtDocPPT  = "ppt"
	ExtDocPPTX = "pptx"
	ExtDocXLS  = "xls"
	ExtDocXLSX = "xlsx"

	ExtFontOTF   = "otf"
	ExtFontTTF   = "ttf"
	ExtFontWOFF  = "woff"
	ExtFontWOFF2 = "woff2"

	ExtImgBMP  = "bmp"
	ExtImgCR2  = "cr2"
	ExtImgDWG  = "dwg"
	ExtImgGIF  = "gif"
	ExtImgHEIF = "heif"
	ExtImgICO  = "ico"
	ExtImgJPG  = "jpg"
	ExtImgJP2  = "jp2"
	ExtImgJXR  = "jxr"
	ExtImgPNG  = "png"
	ExtImgPSD  = "psd"
	ExtImgTIF  = "tif"
	ExtImgWEBP = "webp"

	ExtVideo3GP  = "3gp"
	ExtVideoAVI  = "avi"
	ExtVideoFLV  = "flv"
	ExtVideoM4V  = "m4v"
	ExtVideoMKV  = "mkv"
	ExtVideoMOV  = "mov"
	ExtVideoMP4  = "mp4"
	ExtVideoMPG  = "mpg"
	ExtVideoWEBM = "webm"
	ExtVideoWMV  = "wmv"
)

type FileChecker struct {
	file *multipart.FileHeader

	// list of all authorised types, computed. authorisedTypes[typ] = true|false
	authorisedTypes map[string]bool

	// list of all authorised extensions (defaults + those that have been
	// user-authorised/unauthorised). authorisedExtensions[ext] = true|false
	authorisedExtensions map[string]bool

	// a dictionary of extensions with their corresponding file types.
	// dictionary[ext] = typ
	dictionary map[string]string
}

var (
	availableExtensions = map[string]map[string]bool{
		TypeAPPLICATION: {
			ExtAppDEX:  false,
			ExtAppDEY:  false,
			ExtAppWASM: false,
		},

		TypeARCHIVE: {
			ExtArchive7Z:     false,
			ExtArchiveZ:      false,
			ExtArchiveAR:     false,
			ExtArchiveBZ2:    false,
			ExtArchiveCAB:    false,
			ExtArchiveCRX:    false,
			ExtArchiveDCM:    false,
			ExtArchiveDEB:    false,
			ExtArchiveELF:    false,
			ExtArchiveEOT:    false,
			ExtArchiveEPUB:   false,
			ExtArchiveEXE:    false,
			ExtArchiveGZ:     false,
			ExtArchiveISO:    false,
			ExtArchiveLZ:     false,
			ExtArchiveMACHO:  false,
			ExtArchiveNES:    false,
			ExtArchivePDF:    true, // allowed by default.
			ExtArchivePS:     false,
			ExtArchiveRAR:    false,
			ExtArchiveRPM:    false,
			ExtArchiveRTF:    false,
			ExtArchiveSQLITE: false,
			ExtArchiveSWF:    false,
			ExtArchiveTAR:    false,
			ExtArchiveXZ:     false,
			ExtArchiveZIP:    false,
			ExtArchiveZSTD:   false,
		},

		TypeAUDIO: {
			ExtAudioAAC:  false,
			ExtAudioAIFF: false,
			ExtAudioAMR:  false,
			ExtAudioFLAC: false,
			ExtAudioM4A:  false,
			ExtAudioMID:  false,
			ExtAudioMP3:  false,
			ExtAudioOGG:  false,
			ExtAudioWAV:  false,
		},

		TypeDOCUMENTS: {
			ExtDocDOC:  false,
			ExtDocDOCX: false,
			ExtDocPPT:  false,
			ExtDocPPTX: false,
			ExtDocXLS:  false,
			ExtDocXLSX: false,
		},

		TypeFONT: {
			ExtFontOTF:   false,
			ExtFontTTF:   false,
			ExtFontWOFF:  false,
			ExtFontWOFF2: false,
		},

		TypeIMAGE: {
			ExtImgBMP:  false,
			ExtImgCR2:  false,
			ExtImgDWG:  false,
			ExtImgGIF:  false,
			ExtImgHEIF: false,
			ExtImgICO:  false,
			ExtImgJPG:  true, // allowed by default.
			ExtImgJP2:  false,
			ExtImgJXR:  false,
			ExtImgPNG:  true, // allowed by default.
			ExtImgPSD:  false,
			ExtImgTIF:  false,
			ExtImgWEBP: false,
		},

		TypeVIDEO: {
			ExtVideo3GP:  false,
			ExtVideoAVI:  false,
			ExtVideoFLV:  false,
			ExtVideoM4V:  false,
			ExtVideoMKV:  false,
			ExtVideoMOV:  false,
			ExtVideoMP4:  false,
			ExtVideoMPG:  false,
			ExtVideoWEBM: false,
			ExtVideoWMV:  false,
		},
	}
)

// NewFileChecker returns an instance of FileChecker.
func NewFileChecker(file *multipart.FileHeader) *FileChecker {
	var (
		authorisedTypes      = make(map[string]bool)
		authorisedExtensions = make(map[string]bool)
		dictionary           = make(map[string]string)
	)

	// default authorised extensions
	for typ, extensions := range availableExtensions {
		for ext, authorised := range extensions {
			normalised := normalizeExtension(ext)
			dictionary[normalised] = typ

			if authorised {
				authorisedTypes[typ] = true
				authorisedExtensions[normalised] = true
			}
		}
	}

	return &FileChecker{
		file:                 file,
		authorisedTypes:      authorisedTypes,
		authorisedExtensions: authorisedExtensions,
		dictionary:           dictionary,
	}
}

// GetFileChecker is an alias for NewFileChecker.
//
// Deprecated: use NewFileChecker instead.
func GetFileChecker(file *multipart.FileHeader) *FileChecker {
	return NewFileChecker(file)
}

// SetFile sets the file to be checked.
func (fc *FileChecker) SetFile(file *multipart.FileHeader) {
	if file != nil {
		fc.file = file
	}
}

// SetExtensions sets authorised extensions.
func (fc *FileChecker) SetExtensions(extensions []string) {
	fc.initMaps()

	for _, ext := range extensions {
		normalised := normalizeExtension(ext)
		if typ, found := fc.dictionary[normalised]; found {
			fc.authorisedTypes[typ] = true
			fc.authorisedExtensions[normalised] = true
		}
	}
}

// UnsetExtensions unsets types that were authorised.
func (fc *FileChecker) UnsetExtensions(extensions []string) {
	fc.initMaps()

	// un-authorise the extensions we've been requested
	for _, ext := range extensions {
		fc.authorisedExtensions[normalizeExtension(ext)] = false
	}

	// we un-authorised all types (to re-authorise later below)
	for typ := range fc.authorisedTypes {
		fc.authorisedTypes[typ] = false
	}

	// for all extensions, find those authorised, and hence authorise the
	// corresponding type(s)
	for ext, authorised := range fc.authorisedExtensions {
		if authorised {
			if typ, found := fc.dictionary[ext]; found {
				fc.authorisedTypes[typ] = true
			}
		}
	}
}

// initMaps makes the zero value of FileChecker usable.
func (fc *FileChecker) initMaps() {
	if fc.authorisedTypes == nil {
		fc.authorisedTypes = make(map[string]bool)
	}
	if fc.authorisedExtensions == nil {
		fc.authorisedExtensions = make(map[string]bool)
	}
	if fc.dictionary == nil {
		fc.dictionary = make(map[string]string)
	}
}

// IsAuthorised tells us whether the file is authorised (type and extension).
func (fc *FileChecker) IsAuthorised() bool {
	if fc == nil || fc.file == nil {
		return false
	}

	file, err := fc.file.Open()
	if err != nil {
		return false
	}
	defer func() { _ = file.Close() }()

	// Read as much of the header as possible. A short file is not an error:
	// matchers are expected to inspect only the bytes that are available.
	header := make([]byte, headerSize)
	n, err := io.ReadFull(file, header)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return false
	}
	header = header[:n]

	// cannot match header
	kind, err := filetype.Match(header)
	if err != nil || kind == filetype.Unknown {
		return false
	}

	// verify authorised types
	if !fc.isTypeAuthorised(header) {
		return false
	}

	// extension not among those available or available extension is not
	// authorised (set to false)
	authorised, found := fc.authorisedExtensions[normalizeExtension(kind.Extension)]
	return found && authorised
}

// normalizeExtension makes extension handling case-insensitive and tolerant
// of a leading dot. "zstd" is normalised to "zst" because that is the
// extension reported by h2non/filetype for Zstandard files.
func normalizeExtension(ext string) string {
	ext = strings.ToLower(strings.TrimLeft(strings.TrimSpace(ext), "."))
	if ext == "zstd" {
		return "zst"
	}
	return ext
}

// isTypeAuthorised is a private method. Checks if type of file is authorised.
func (fc *FileChecker) isTypeAuthorised(header []byte) bool {
	if fc.authorisedTypes[TypeAPPLICATION] && filetype.IsApplication(header) {
		return true
	}

	if fc.authorisedTypes[TypeARCHIVE] && filetype.IsArchive(header) {
		return true
	}

	if fc.authorisedTypes[TypeAUDIO] && filetype.IsAudio(header) {
		return true
	}

	if fc.authorisedTypes[TypeDOCUMENTS] && filetype.IsDocument(header) {
		return true
	}

	if fc.authorisedTypes[TypeFONT] && filetype.IsFont(header) {
		return true
	}

	if fc.authorisedTypes[TypeIMAGE] && filetype.IsImage(header) {
		return true
	}

	if fc.authorisedTypes[TypeVIDEO] && filetype.IsVideo(header) {
		return true
	}

	return false
}
