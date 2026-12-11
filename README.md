# FileChecker

Utility to check whether files (e.g. uploaded) are of the authorised types
before saving them on disk.

It sniffs the file's magic bytes with
[`h2non/filetype`](https://github.com/h2non/filetype), so a file's content must
match its detected type. The detected extension must also be authorised.

## Usage

```go
var uploadedFile *multipart.FileHeader

fc := filechecker.NewFileChecker(uploadedFile)
if !fc.IsAuthorised() {
	fmt.Println("File not authorised")
}
```

## Defaults

The following extensions are authorised by default:

- `pdf`
- `jpg`
- `png`

## Configuring allowed extensions

```go
fc := filechecker.NewFileChecker(uploadedFile)

// Allow WebP images, ZIP archives and MP3 audio.
fc.SetExtensions([]string{"webp", "zip", "mp3"})

// Later, remove one of them again.
fc.UnsetExtensions([]string{"mp3"})

if !fc.IsAuthorised() {
	fmt.Println("File not authorised")
}
```

Extension names are case-insensitive and tolerate a leading dot
(`".PNG"`, `"PNG"` and `"png"` are equivalent).

`GetFileChecker` is kept as a deprecated alias for `NewFileChecker`.

## Tests

```sh
go test ./...
go test -race -cover ./...
go test -run '^$' -fuzz FuzzIsTypeAuthorised -fuzztime 10s
```
