//go:build windows

package main

import (
	_ "embed"
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	stddraw "image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

//go:embed convert.ico
var icoData []byte

// ── FFmpeg ────────────────────────────────────────────────────────────────────

const ffmpegURL = "https://github.com/BtbN/FFmpeg-Builds/releases/download/latest/ffmpeg-master-latest-win64-gpl.zip"

func ffmpegExe() string {
	dir, _ := os.UserConfigDir()
	return filepath.Join(dir, "Convert", "ffmpeg.exe")
}

func ffmpegReady() bool {
	_, err := os.Stat(ffmpegExe())
	return err == nil
}

func downloadFFmpeg(onProgress func(pct int, msg string)) error {
	os.MkdirAll(filepath.Dir(ffmpegExe()), 0755)

	onProgress(0, "Connecting to GitHub…")
	resp, err := http.Get(ffmpegURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	total := resp.ContentLength
	onProgress(0, fmt.Sprintf("Downloading FFmpeg (%.0f MB)…", float64(total)/(1<<20)))

	var buf bytes.Buffer
	pr := &progressReader{r: resp.Body, total: total, fn: func(done int64) {
		if total > 0 {
			onProgress(int(done*85/total), fmt.Sprintf("Downloading… %.0f / %.0f MB",
				float64(done)/(1<<20), float64(total)/(1<<20)))
		}
	}}
	if _, err = io.Copy(&buf, pr); err != nil {
		return err
	}

	onProgress(86, "Extracting ffmpeg.exe…")
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		return err
	}
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/bin/ffmpeg.exe") {
			rc, err := f.Open()
			if err != nil {
				return err
			}
			data, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return err
			}
			onProgress(98, "Saving…")
			if err := os.WriteFile(ffmpegExe(), data, 0755); err != nil {
				return err
			}
			onProgress(100, "FFmpeg ready")
			return nil
		}
	}
	return fmt.Errorf("ffmpeg.exe not found in archive")
}

type progressReader struct {
	r     io.Reader
	total int64
	done  int64
	fn    func(int64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.done += int64(n)
	p.fn(p.done)
	return n, err
}

// ── Format tables ─────────────────────────────────────────────────────────────

var imgExts = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true,
	".bmp": true, ".gif": true, ".webp": true, ".ico": true,
}
var vidExts = map[string]bool{
	".mp4": true, ".mov": true, ".avi": true, ".mkv": true,
	".webm": true, ".mp3": true, ".wav": true, ".flac": true, ".aac": true,
}

var fmtMap = map[string][]string{
	".jpg":  {"png", "bmp", "gif", "ico", "webp"},
	".jpeg": {"png", "bmp", "gif", "ico", "webp"},
	".png":  {"jpg", "bmp", "gif", "ico", "webp"},
	".bmp":  {"jpg", "png", "gif", "ico"},
	".gif":  {"jpg", "png", "bmp", "ico"},
	".webp": {"jpg", "png", "bmp", "gif", "ico"},
	".ico":  {"jpg", "png", "bmp"},
	".mp4":  {"mov", "avi", "mkv", "gif", "mp3", "wav"},
	".mov":  {"mp4", "avi", "mkv", "gif", "mp3", "wav"},
	".avi":  {"mp4", "mov", "mkv", "gif", "mp3", "wav"},
	".mkv":  {"mp4", "mov", "avi", "gif", "mp3", "wav"},
	".webm": {"mp4", "mov", "avi", "gif", "mp3", "wav"},
	".mp3":  {"wav", "flac", "aac", "mp4"},
	".wav":  {"mp3", "flac", "aac"},
	".flac": {"mp3", "wav", "aac"},
	".aac":  {"mp3", "wav", "flac"},
}

// ── Conversion ────────────────────────────────────────────────────────────────

func convertImage(src, dst string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()

	var img image.Image
	ext := strings.ToLower(filepath.Ext(src))
	if ext == ".webp" {
		img, err = webp.Decode(f)
	} else {
		img, _, err = image.Decode(f)
	}
	if err != nil {
		return err
	}

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()

	switch strings.ToLower(filepath.Ext(dst)) {
	case ".jpg", ".jpeg":
		return jpeg.Encode(out, img, &jpeg.Options{Quality: 92})
	case ".png":
		return png.Encode(out, img)
	case ".bmp":
		return bmp.Encode(out, img)
	case ".gif":
		rgba := image.NewNRGBA(img.Bounds())
		stddraw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, stddraw.Src)
		return gif.Encode(out, rgba, nil)
	case ".ico":
		return writeIco(out, img)
	default:
		return fmt.Errorf("unsupported format")
	}
}

func writeIco(w io.Writer, img image.Image) error {
	const sz = 256
	dst := image.NewNRGBA(image.Rect(0, 0, sz, sz))
	xdraw.BiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), xdraw.Over, nil)

	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, dst); err != nil {
		return err
	}
	data := pngBuf.Bytes()
	size := uint32(len(data))
	offset := uint32(22)
	// ICO header (6 bytes) + directory entry (16 bytes) = 22 bytes before image data
	w.Write([]byte{0, 0, 1, 0, 1, 0})
	w.Write([]byte{
		0, 0, 0, 0, 1, 0, 32, 0, // width=0(256), height=0(256), colorCount=0, reserved=0, planes=1, bitCount=32
		byte(size), byte(size >> 8), byte(size >> 16), byte(size >> 24),
		byte(offset), byte(offset >> 8), byte(offset >> 16), byte(offset >> 24),
	})
	_, err := w.Write(data)
	return err
}

func convertVideo(src, dst string) error {
	cmd := exec.Command(ffmpegExe(), "-y", "-i", src, dst)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w\n%s", err, string(out))
	}
	return nil
}

// ── UI ────────────────────────────────────────────────────────────────────────

var (
	mw         *walk.MainWindow
	fileModel  = &fileListModel{}
	fileTable  *walk.TableView
	fmtCombo   *walk.ComboBox
	convertBtn *walk.PushButton
	statusLbl  *walk.Label
	progressPB *walk.ProgressBar
)

func main() {
	if err := (MainWindow{
		AssignTo: &mw,
		Title:    "Convert",
		MinSize:  Size{Width: 480, Height: 380},
		Size:     Size{Width: 580, Height: 460},
		Layout:   VBox{MarginsZero: true, SpacingZero: true},
		Children: []Widget{
			// Toolbar row
			Composite{
				Layout: HBox{Margins: Margins{Left: 12, Top: 10, Right: 12, Bottom: 6}},
				Children: []Widget{
					PushButton{
						Text:      "Add files…",
						Font:      Font{Family: "Segoe UI", PointSize: 9},
						OnClicked: browseFiles,
					},
					PushButton{
						Text:      "Clear",
						Font:      Font{Family: "Segoe UI", PointSize: 9},
						OnClicked: clearFiles,
					},
					HSpacer{},
					Label{Text: "Convert to:", Font: Font{Family: "Segoe UI", PointSize: 9}},
					ComboBox{
						AssignTo: &fmtCombo,
						Font:     Font{Family: "Segoe UI", PointSize: 9},
						MinSize:  Size{Width: 80},
					},
					PushButton{
						AssignTo:  &convertBtn,
						Text:      "Convert",
						Font:      Font{Family: "Segoe UI", PointSize: 9},
						OnClicked: onConvert,
					},
				},
			},
			// File table
			TableView{
				AssignTo:            &fileTable,
				Model:               fileModel,
				LastColumnStretched: true,
				Font:                Font{Family: "Segoe UI", PointSize: 9},
				Columns: []TableViewColumn{
					{Title: "File", Width: 200},
					{Title: "Location", Width: 300},
					{Title: "Type", Width: 80},
				},
				ContextMenuItems: []MenuItem{
					Action{Text: "Remove", OnTriggered: removeSelected},
				},
			},
			// Progress bar
			ProgressBar{
				AssignTo: &progressPB,
				MinValue: 0,
				MaxValue: 100,
				Visible:  false,
			},
			// Status
			Composite{
				Layout: HBox{Margins: Margins{Left: 10, Top: 3, Right: 10, Bottom: 3}},
				Children: []Widget{
					Label{
						AssignTo: &statusLbl,
						Text:     "Add files to convert",
						Font:     Font{Family: "Segoe UI", PointSize: 8},
					},
				},
			},
		},
	}).Create(); err != nil {
		panic(err)
	}

	tmp := filepath.Join(os.TempDir(), "convert_icon.ico")
	if os.WriteFile(tmp, icoData, 0600) == nil {
		if icon, err := walk.NewIconFromFile(tmp); err == nil {
			mw.SetIcon(icon)
		}
		os.Remove(tmp)
	}

	mw.Run()
}

// ── File list model ───────────────────────────────────────────────────────────

type fileEntry struct{ name, loc, typ string }

type fileListModel struct {
	walk.TableModelBase
	items []fileEntry
}

func (m *fileListModel) RowCount() int { return len(m.items) }
func (m *fileListModel) Value(row, col int) interface{} {
	if row >= len(m.items) {
		return nil
	}
	e := m.items[row]
	switch col {
	case 0:
		return e.name
	case 1:
		return e.loc
	case 2:
		return e.typ
	}
	return nil
}

// ── Actions ───────────────────────────────────────────────────────────────────

func browseFiles() {
	dlg := new(walk.FileDialog)
	dlg.Title = "Select files"
	dlg.Filter = "All supported|*.jpg;*.jpeg;*.png;*.bmp;*.gif;*.webp;*.ico;*.mp4;*.mov;*.avi;*.mkv;*.webm;*.mp3;*.wav;*.flac;*.aac|All files|*.*"
	if ok, _ := dlg.ShowOpenMultiple(mw); ok {
		addFiles(dlg.FilePaths)
	}
}

func addFiles(paths []string) {
	seen := make(map[string]bool)
	for _, e := range fileModel.items {
		seen[filepath.Join(e.loc, e.name)] = true
	}
	for _, p := range paths {
		if seen[p] {
			continue
		}
		ext := strings.ToLower(filepath.Ext(p))
		if !imgExts[ext] && !vidExts[ext] {
			continue
		}
		seen[p] = true
		typ := strings.TrimPrefix(ext, ".")
		fileModel.items = append(fileModel.items, fileEntry{
			name: filepath.Base(p),
			loc:  filepath.Dir(p),
			typ:  strings.ToUpper(typ),
		})
	}
	fileModel.PublishRowsReset()
	updateFormats()
	statusLbl.SetText(fmt.Sprintf("%d file(s) ready", len(fileModel.items)))
}

func clearFiles() {
	fileModel.items = nil
	fileModel.PublishRowsReset()
	fmtCombo.SetModel([]string{})
	statusLbl.SetText("Add files to convert")
}

func removeSelected() {
	idx := fileTable.CurrentIndex()
	if idx < 0 || idx >= len(fileModel.items) {
		return
	}
	fileModel.items = append(fileModel.items[:idx], fileModel.items[idx+1:]...)
	fileModel.PublishRowsReset()
	updateFormats()
	statusLbl.SetText(fmt.Sprintf("%d file(s) ready", len(fileModel.items)))
}

func updateFormats() {
	if len(fileModel.items) == 0 {
		fmtCombo.SetModel([]string{})
		return
	}
	var common []string
	for i, e := range fileModel.items {
		ext := "." + strings.ToLower(e.typ)
		avail := fmtMap[ext]
		if i == 0 {
			common = avail
		} else {
			common = intersect(common, avail)
		}
	}
	fmtCombo.SetModel(common)
	if len(common) > 0 {
		fmtCombo.SetCurrentIndex(0)
	}
}

func intersect(a, b []string) []string {
	set := make(map[string]bool)
	for _, s := range b {
		set[s] = true
	}
	var out []string
	for _, s := range a {
		if set[s] {
			out = append(out, s)
		}
	}
	return out
}

func onConvert() {
	if len(fileModel.items) == 0 {
		walk.MsgBox(mw, "No files", "Add some files first.", walk.MsgBoxOK|walk.MsgBoxIconWarning)
		return
	}
	idx := fmtCombo.CurrentIndex()
	if idx < 0 {
		walk.MsgBox(mw, "No format", "Select an output format.", walk.MsgBoxOK|walk.MsgBoxIconWarning)
		return
	}
	fmts := fmtCombo.Model().([]string)
	ext := "." + fmts[idx]

	needFF := false
	for _, e := range fileModel.items {
		if vidExts["."+strings.ToLower(e.typ)] {
			needFF = true
			break
		}
	}

	if needFF && !ffmpegReady() {
		res := walk.MsgBox(mw, "FFmpeg needed",
			"Video conversion requires FFmpeg (~80 MB download).\nDownload automatically now?",
			walk.MsgBoxYesNo|walk.MsgBoxIconQuestion)
		if res != 6 { // IDYES
			return
		}
		go func() {
			if err := runDownload(); err == nil {
				mw.Synchronize(func() { go doConvert(ext) })
			}
		}()
		return
	}

	go doConvert(ext)
}

func runDownload() error {
	mw.Synchronize(func() {
		progressPB.SetVisible(true)
		convertBtn.SetEnabled(false)
	})
	err := downloadFFmpeg(func(pct int, msg string) {
		mw.Synchronize(func() {
			progressPB.SetValue(pct)
			statusLbl.SetText(msg)
		})
	})
	mw.Synchronize(func() {
		progressPB.SetVisible(false)
		convertBtn.SetEnabled(true)
		if err != nil {
			statusLbl.SetText("Download failed: " + err.Error())
			walk.MsgBox(mw, "Download failed", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		}
	})
	return err
}

func doConvert(ext string) {
	items := fileModel.items
	total := len(items)
	mw.Synchronize(func() {
		progressPB.SetVisible(true)
		progressPB.SetValue(0)
		convertBtn.SetEnabled(false)
	})

	done, failed := 0, 0
	for i, e := range items {
		src := filepath.Join(e.loc, e.name)
		suggestedName := strings.TrimSuffix(e.name, filepath.Ext(e.name)) + ext
		tmpDst := filepath.Join(os.TempDir(), "convert_tmp_"+suggestedName)

		mw.Synchronize(func() {
			statusLbl.SetText(fmt.Sprintf("Converting %s…", e.name))
			progressPB.SetValue(i * 100 / total)
		})

		// Convert to temp file
		srcExt := "." + strings.ToLower(e.typ)
		var err error
		if imgExts[srcExt] {
			err = convertImage(src, tmpDst)
		} else {
			err = convertVideo(src, tmpDst)
		}

		if err != nil {
			failed++
			errMsg := err.Error()
			mw.Synchronize(func() {
				statusLbl.SetText(fmt.Sprintf("Failed: %s", e.name))
				walk.MsgBox(mw, "Conversion failed", fmt.Sprintf("%s\n\n%s", e.name, errMsg), walk.MsgBoxOK|walk.MsgBoxIconError)
			})
			os.Remove(tmpDst)
			continue
		}

		// Ask where to save — use a channel so the goroutine blocks until dialog returns
		var savePath string
		dialogDone := make(chan struct{})
		mw.Synchronize(func() {
			defer close(dialogDone)
			dlg := new(walk.FileDialog)
			dlg.Title = "Save as…"
			dlg.FilePath = filepath.Join(e.loc, suggestedName)
			fmtLabel := strings.ToUpper(strings.TrimPrefix(ext, "."))
			dlg.Filter = fmtLabel + " files|*" + ext + "|All files|*.*"
			if ok, _ := dlg.ShowSave(mw); ok {
				savePath = dlg.FilePath
			}
		})
		<-dialogDone

		if savePath == "" {
			os.Remove(tmpDst)
			continue
		}

		if err := os.Rename(tmpDst, savePath); err != nil {
			// Rename across drives fails; fall back to copy
			if in, err2 := os.Open(tmpDst); err2 == nil {
				if out, err3 := os.Create(savePath); err3 == nil {
					io.Copy(out, in)
					out.Close()
				}
				in.Close()
				os.Remove(tmpDst)
			}
		}
		done++
	}

	mw.Synchronize(func() {
		progressPB.SetValue(100)
		progressPB.SetVisible(false)
		convertBtn.SetEnabled(true)
		if failed == 0 && done > 0 {
			statusLbl.SetText(fmt.Sprintf("Done — %d file(s) saved", done))
		} else if done == 0 && failed == 0 {
			statusLbl.SetText("Cancelled")
		} else {
			statusLbl.SetText(fmt.Sprintf("Done — %d saved, %d failed", done, failed))
		}
	})
}
