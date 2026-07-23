# Convert

A lightweight file converter for Windows. Convert images and videos with no setup — just run the exe.

![Convert](preview.png)

## Download

Grab the latest `Convert.exe` from the [Releases](https://github.com/shix14/Convert/releases) page.

Single executable, no installer, no .NET required.

## Features

- Convert images between **JPG, PNG, BMP, GIF, WEBP, ICO**
- Convert videos between **MP4, MOV, AVI, MKV, WEBM** and audio to **MP3, WAV, FLAC, AAC**
- FFmpeg downloads automatically on first video conversion (~80 MB, stored in `%APPDATA%\Convert`)
- Choose exactly where to save each output file
- Drag-and-drop multiple files at once
- Right-click a file in the list to remove it

## Usage

1. Click **Add files…** and select one or more files
2. Pick an output format from the **Convert to** dropdown
3. Click **Convert** — a Save As dialog appears for each file

## Supported Conversions

| Input | Output formats |
|-------|----------------|
| JPG / PNG | PNG, JPG, BMP, GIF, ICO, WEBP |
| BMP | JPG, PNG, GIF, ICO |
| GIF | JPG, PNG, BMP, ICO |
| WEBP | JPG, PNG, BMP, GIF, ICO |
| ICO | JPG, PNG, BMP |
| MP4 / MOV / AVI / MKV | MP4, MOV, AVI, MKV, GIF, MP3, WAV |
| MP3 / WAV / FLAC / AAC | MP3, WAV, FLAC, AAC |

## Build from source

Requires [Go](https://go.dev/dl/) and [rsrc](https://github.com/akavel/rsrc).

```bash
go install github.com/akavel/rsrc@latest
rsrc -manifest app.manifest -ico convert.ico -o rsrc.syso
go build -ldflags="-H windowsgui -s -w" -o Convert.exe .
```

## License

MIT
