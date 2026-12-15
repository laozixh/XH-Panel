package panel

import (
	"golang.org/x/text/encoding/simplifiedchinese"
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"sun-panel/api/api_v1/common/apiReturn"
	"sun-panel/api/api_v1/common/base"
	"sun-panel/global"
	"sun-panel/lib/cmn"

	"github.com/gin-gonic/gin"
)

// WebBackground 动态网页背景。
//
// 面板本身只负责三件事：把用户给的网页包解开、落到 uploads 下可持久化的目录、
// 让前端用 iframe 指向它。具体背景是什么页面都无所谓，包里有一个 html 入口即可；
// 多个 html 时交给用户在界面上选，不再强制叫 index.html。
//
// 之所以不把背景包内置进镜像：这类资源往往是第三方作品，授权不明，
// 内置会让仓库和镜像体积暴涨（单个池塘包就 60MB），升级也要跟着发版。
// 交给用户按需安装，既避开了授权问题，也让"以后可以设置其他同类型背景"成为默认能力。
type WebBackground struct{}

// webBackgroundRoot 返回某个用户存放网页背景的根目录。
// 放在 uploads 下有三个好处：Docker 已把 uploads 挂到持久卷、
// 已有的静态路由会直接把它托管出去、.gitignore 也已忽略，不会被误提交。
func webBackgroundRoot(userId uint) string {
	sourcePath := global.Config.GetValueStringOrDefault("base", "source_path")
	sourcePath = strings.TrimRight(strings.ReplaceAll(sourcePath, "\\", "/"), "/")
	if sourcePath == "" {
		sourcePath = "./uploads"
	}
	return fmt.Sprintf("%s/webbackgrounds/u%d", sourcePath, userId)
}

// webBackgroundURLPrefix 是 webBackgroundRoot 对应的可访问 URL 前缀。
func webBackgroundURLPrefix(userId uint) string {
	return fmt.Sprintf("/uploads/webbackgrounds/u%d", userId)
}

type webBackgroundMeta struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Entry       string `json:"entry"`
	URL         string `json:"url"`
	Source      string `json:"source"`
	InstalledAt string `json:"installedAt"`
	Size        int64  `json:"size"`
	// Candidates 是压缩包里所有可当入口的 html 文件（相对路径）。
	// 包里有多个 html 时始终返回，方便用户在列表里随时更换入口。
	Candidates []string `json:"candidates,omitempty"`
	// NeedEntry 为 true 表示还没定入口，前端要弹出选择框让用户选。
	NeedEntry bool `json:"needEntry,omitempty"`
}

// webBackgroundAssetManifest 是安装时生成的同目录资源清单。
// 浏览器不允许列出 HTTP 目录，网页背景（例如粒子人像页）想"自动识别同目录图片"
// 只能读这份清单；放在包根目录，背景页用相对路径 fetch 即可。
type webBackgroundAssetManifest struct {
	Version int      `json:"version"`
	Images  []string `json:"images"`
}

const webBackgroundAssetManifestFile = "assets-manifest.json"

// sanitizeID 只允许安全字符，避免用 id 拼路径时被穿越。
func sanitizeID(id string) string {
	id = strings.TrimSpace(id)
	var b strings.Builder
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		}
	}
	return b.String()
}

func readWebBackgroundMeta(dir string, userId uint) (webBackgroundMeta, bool) {
	meta := webBackgroundMeta{}
	if b, err := os.ReadFile(filepath.Join(dir, "meta.json")); err == nil {
		_ = json.Unmarshal(b, &meta)
	}
	if meta.ID == "" {
		meta.ID = filepath.Base(dir)
	}
	if meta.Name == "" {
		meta.Name = meta.ID
	}

	// 老包升级后可能没有资源清单，这里补一份，网页背景即可自动识别同目录图片
	ensureAssetManifest(dir)

	candidates := htmlCandidates(dir, 40)
	if len(candidates) == 0 {
		return meta, false
	}

	// 入口是否已经确定：meta.Entry 有值且文件真实存在
	hasEntry := false
	if meta.Entry != "" {
		if ok, _ := cmn.PathExists(filepath.Join(dir, filepath.FromSlash(meta.Entry))); ok {
			hasEntry = true
		}
	}
	if !hasEntry && len(candidates) == 1 {
		// 包里只有一个 html（哪怕不叫 index.html）就直接用它
		meta.Entry = candidates[0]
		hasEntry = true
	}

	// 多个 html 时始终给出候选列表，已选入口的也能在界面上"更换入口"
	if len(candidates) > 1 {
		meta.Candidates = candidates
	} else {
		meta.Candidates = nil
	}
	if hasEntry {
		meta.NeedEntry = false
		meta.URL = fmt.Sprintf("%s/%s/%s", webBackgroundURLPrefix(userId), meta.ID, meta.Entry)
	} else {
		meta.Entry = ""
		meta.NeedEntry = true
		meta.URL = ""
	}
	meta.Size = dirSize(dir)
	return meta, true
}

// isHTMLFile 判断文件名是不是 html 页面。
func isHTMLFile(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".html", ".htm":
		return true
	}
	return false
}

// htmlCandidates 收集 dir 下所有可当入口的 html 文件（相对路径，正斜杠）。
//
// 之所以不强制叫 index.html：不少网页背景包把主页面命名成 start.html / home.html，
// 甚至一个包里带好几个 html（主题切换、演示页）。这里把能找到的都列出来，
// 让用户在界面上自己挑，index.html 排最前（绝大多数情况它就是对的那个）。
func htmlCandidates(dir string, limit int) []string {
	if limit <= 0 {
		limit = 40
	}
	out := []string{}
	root := filepath.Clean(dir)
	// 只看三层，包得太深的目录基本不是正常的网页背景包
	_ = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(root, p)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if strings.Count(rel, "/") > 2 {
			return nil
		}
		if !isHTMLFile(rel) {
			return nil
		}
		out = append(out, rel)
		if len(out) >= limit {
			return io.EOF
		}
		return nil
	})
	// index.html 优先，其余按路径排序，保证每次列出来的顺序稳定
	sort.SliceStable(out, func(i, j int) bool {
		iIdx := strings.EqualFold(path.Base(out[i]), "index.html")
		jIdx := strings.EqualFold(path.Base(out[j]), "index.html")
		if iIdx != jIdx {
			return iIdx
		}
		if iIdx && jIdx {
			// 都在根目录的 index.html 更优先
			return strings.Count(out[i], "/") < strings.Count(out[j], "/")
		}
		return out[i] < out[j]
	})
	return out
}

// ensureAssetManifest 在网页背景包根目录生成同目录图片清单。
// 浏览器不能列出 HTTP 目录，背景页想自动识别同目录图片只能读这份 json；
// 已经安装过的旧包在列表刷新时也会自动补上，无需用户重新上传。
func ensureAssetManifest(dir string) {
	root := filepath.Clean(dir)
	manifestPath := filepath.Join(root, webBackgroundAssetManifestFile)

	images := []string{}
	_ = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(root, p)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if rel == webBackgroundAssetManifestFile || strings.Count(rel, "/") > 2 {
			return nil
		}
		switch strings.ToLower(path.Ext(rel)) {
		case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".avif", ".bmp":
			images = append(images, rel)
		}
		return nil
	})
	sort.Strings(images)

	manifest := webBackgroundAssetManifest{Version: 1, Images: images}
	if b, err := json.MarshalIndent(manifest, "", "  "); err == nil {
		if old, readErr := os.ReadFile(manifestPath); readErr != nil || string(old) != string(b) {
			_ = os.WriteFile(manifestPath, b, 0o644)
		}
	}
}

func dirSize(dir string) int64 {
	var total int64
	_ = filepath.Walk(dir, func(_ string, info os.FileInfo, err error) error {
		if err == nil && info != nil && !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total
}

// flattenEntry 如果入口不在根目录，把入口所在的目录整体搬到根目录，
// 这样相对路径（assets/xxx.png）不会因为多一层而失效。
func flattenEntry(dest string, entry string) error {
	if entry == "index.html" || !strings.Contains(entry, "/") {
		return nil
	}
	sub := filepath.Join(dest, filepath.FromSlash(path.Dir(entry)))
	tmp := dest + ".flatten"
	if err := os.Rename(sub, tmp); err != nil {
		return err
	}
	entries, err := os.ReadDir(tmp)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := os.Rename(filepath.Join(tmp, e.Name()), filepath.Join(dest, e.Name())); err != nil {
			return err
		}
	}
	_ = os.RemoveAll(tmp)
	return nil
}

// extractZip 解压到 dest，逐项校验落点必须仍在 dest 内（防 zip-slip）。
func extractZip(r *zip.Reader, dest string) error {
	destClean := filepath.Clean(dest)
	for _, f := range r.File {
		rawName := strings.ReplaceAll(f.Name, "\\", "/")
		// Windows 打包的中文文件名多为 GBK（未置 UTF-8 标志），先尝试按 GBK 还原
		if f.NonUTF8 || !utf8.ValidString(rawName) {
			if decoded, derr := simplifiedchinese.GBK.NewDecoder().String(rawName); derr == nil && decoded != "" {
				rawName = strings.ReplaceAll(decoded, "\\", "/")
			}
		}
		rel := strings.TrimPrefix(path.Clean("/"+rawName), "/")
		if rel == "" || rel == "." {
			continue
		}
		target := filepath.Join(destClean, filepath.FromSlash(rel))
		if target != destClean && !strings.HasPrefix(target, destClean+string(os.PathSeparator)) {
			continue
		}
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(target, 0o755)
			continue
		}
		// 单个文件上限 512MB，避免恶意压缩包把磁盘写满
		if f.UncompressedSize64 > 512<<20 {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(target)
		if err != nil {
			rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, io.LimitReader(rc, 512<<20))
		out.Close()
		rc.Close()
		if copyErr != nil {
			return copyErr
		}
	}
	return nil
}

// installZipFile 解压一个 zip 文件到 userId 下的新目录，返回元信息。
//
// 找不到 index.html 时不再直接报错：把包里所有 html 列进 meta.Candidates
// 并置 NeedEntry，交给前端弹窗让用户选，选完再调 SetEntry 定下来。
func installZipFile(userId uint, zipPath string, name string, source string) (webBackgroundMeta, error) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return webBackgroundMeta{}, err
	}
	defer r.Close()

	root := webBackgroundRoot(userId)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return webBackgroundMeta{}, err
	}

	id := newWebBackgroundID(name)
	dest := filepath.Join(root, id)
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return webBackgroundMeta{}, err
	}
	if err := extractZip(&r.Reader, dest); err != nil {
		_ = os.RemoveAll(dest)
		return webBackgroundMeta{}, err
	}

	meta := webBackgroundMeta{
		ID:          id,
		Name:        name,
		Source:      source,
		InstalledAt: time.Now().Format("2006-01-02 15:04:05"),
	}

	// 扫描包里所有 html：只有一个就直接当入口（叫什么名字都行），
	// 多个则把候选交给前端让用户挑/随时更换，不再强制 index.html。
	candidates := htmlCandidates(dest, 40)
	if len(candidates) == 0 {
		_ = os.RemoveAll(dest)
		return webBackgroundMeta{}, fmt.Errorf("压缩包里没有找到 html 页面")
	}
	if len(candidates) == 1 {
		entry := candidates[0]
		if err := flattenEntry(dest, entry); err != nil {
			_ = os.RemoveAll(dest)
			return webBackgroundMeta{}, err
		}
		meta.Entry = path.Base(entry)
	} else {
		meta.Candidates = candidates
		meta.NeedEntry = true
	}
	// 生成同目录图片清单，供背景页自动识别图片
	ensureAssetManifest(dest)
	writeMetaFile(dest, meta)

	if !meta.NeedEntry {
		meta.URL = fmt.Sprintf("%s/%s/%s", webBackgroundURLPrefix(userId), meta.ID, meta.Entry)
	}
	meta.Size = dirSize(dest)
	return meta, nil
}

// newWebBackgroundID 生成安全且不重复的目录名。
func newWebBackgroundID(name string) string {
	id := sanitizeID(name)
	if id == "" {
		id = "web"
	}
	if len(id) > 40 {
		id = id[:40]
	}
	return fmt.Sprintf("%s-%s", id, cmn.Md5(fmt.Sprintf("%s%d", name, time.Now().UnixNano()))[:8])
}

// writeMetaFile 把元信息写进目录，忽略错误（meta.json 只是加速读取的缓存）。
func writeMetaFile(dir string, meta webBackgroundMeta) {
	stored := meta
	stored.Candidates = nil
	stored.NeedEntry = false
	stored.URL = ""
	stored.Size = 0
	if b, err := json.MarshalIndent(stored, "", "  "); err == nil {
		_ = os.WriteFile(filepath.Join(dir, "meta.json"), b, 0o644)
	}
}

// installHTMLFile 安装单个 html 文件作为网页背景。
//
// 单文件背景没有资源目录，所以只把这一个文件拷进目录。
// 如果这个 html 依赖同目录下的 js/css，那它本来就该打成 zip 上传。
func installHTMLFile(userId uint, htmlPath string, origName string) (webBackgroundMeta, error) {
	name := strings.TrimSuffix(origName, path.Ext(origName))
	if strings.TrimSpace(name) == "" {
		name = "web-background"
	}

	root := webBackgroundRoot(userId)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return webBackgroundMeta{}, err
	}
	id := newWebBackgroundID(name)
	dest := filepath.Join(root, id)
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return webBackgroundMeta{}, err
	}

	entry := "index.html"
	target := filepath.Join(dest, entry)
	if err := copyFile(htmlPath, target); err != nil {
		_ = os.RemoveAll(dest)
		return webBackgroundMeta{}, err
	}

	meta := webBackgroundMeta{
		ID:          id,
		Name:        name,
		Entry:       entry,
		Source:      "upload-html",
		InstalledAt: time.Now().Format("2006-01-02 15:04:05"),
	}
	writeMetaFile(dest, meta)
	meta.URL = fmt.Sprintf("%s/%s/%s", webBackgroundURLPrefix(userId), meta.ID, meta.Entry)
	meta.Size = dirSize(dest)
	return meta, nil
}

func copyFile(src string, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	// 单文件上限 8MB，够放任何一个手写/导出的背景页面
	_, copyErr := io.Copy(out, io.LimitReader(in, 8<<20))
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

type webBackgroundListResp struct {
	List []webBackgroundMeta `json:"list"`
}

// List 列出当前用户已安装的网页背景。
func (a *WebBackground) List(c *gin.Context) {
	userInfo, _ := base.GetCurrentUserInfo(c)
	root := webBackgroundRoot(userInfo.ID)
	list := []webBackgroundMeta{}

	entries, err := os.ReadDir(root)
	if err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			if meta, ok := readWebBackgroundMeta(filepath.Join(root, e.Name()), userInfo.ID); ok {
				list = append(list, meta)
			}
		}
	}
	// 最近安装的排在前面
	sort.SliceStable(list, func(i, j int) bool { return list[i].InstalledAt > list[j].InstalledAt })

	apiReturn.SuccessData(c, webBackgroundListResp{List: list})
}

// Install 安装网页背景。两种来源二选一：
//   - multipart 字段 file：用户上传的 zip
//   - JSON 字段 url：由服务器下载 zip（内置预设和自建地址都走这里）
func (a *WebBackground) Install(c *gin.Context) {
	userInfo, _ := base.GetCurrentUserInfo(c)

	// 1) 上传 zip 或单个 html
	if f, err := c.FormFile("file"); err == nil && f != nil {
		if f.Size > 256<<20 {
			apiReturn.ErrorParamFomat(c, "文件超过 256MB")
			return
		}
		ext := strings.ToLower(path.Ext(f.Filename))
		isHTML := ext == ".html" || ext == ".htm"
		if !isHTML && ext != ".zip" {
			apiReturn.ErrorParamFomat(c, "只支持 .zip 或 .html 文件")
			return
		}
		tmp, err := os.CreateTemp("", "xh-webbg-*"+ext)
		if err != nil {
			apiReturn.Error(c, err.Error())
			return
		}
		tmpPath := tmp.Name()
		tmp.Close()
		defer os.Remove(tmpPath)
		if err := c.SaveUploadedFile(f, tmpPath); err != nil {
			apiReturn.Error(c, err.Error())
			return
		}
		var meta webBackgroundMeta
		if isHTML {
			meta, err = installHTMLFile(userInfo.ID, tmpPath, f.Filename)
		} else {
			name := strings.TrimSuffix(f.Filename, path.Ext(f.Filename))
			if name == "" {
				name = "web-background"
			}
			meta, err = installZipFile(userInfo.ID, tmpPath, name, "upload")
		}
		if err != nil {
			apiReturn.Error(c, err.Error())
			return
		}
		apiReturn.SuccessData(c, meta)
		return
	}

	// 2) 服务器下载
	req := struct {
		URL  string `json:"url"`
		Name string `json:"name"`
	}{}
	if err := c.ShouldBindJSON(&req); err != nil {
		apiReturn.ErrorParamFomat(c, err.Error())
		return
	}
	rawURL := strings.TrimSpace(req.URL)
	if rawURL == "" {
		apiReturn.ErrorParamFomat(c, "url 不能为空")
		return
	}
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		apiReturn.ErrorParamFomat(c, "只支持 http/https 地址")
		return
	}

	tmp, err := os.CreateTemp("", "xh-webbg-*.zip")
	if err != nil {
		apiReturn.Error(c, err.Error())
		return
	}
	tmpPath := tmp.Name()
	tmp.Close()
	defer os.Remove(tmpPath)

	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Get(rawURL)
	if err != nil {
		apiReturn.Error(c, err.Error())
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiReturn.Error(c, fmt.Sprintf("下载失败：HTTP %d", resp.StatusCode))
		return
	}

	out, err := os.Create(tmpPath)
	if err != nil {
		apiReturn.Error(c, err.Error())
		return
	}
	// 上限 256MB，超出即中断，避免被超大文件拖垮磁盘
	n, copyErr := io.Copy(out, io.LimitReader(resp.Body, 256<<20))
	out.Close()
	if copyErr != nil {
		apiReturn.Error(c, copyErr.Error())
		return
	}
	if n == 0 {
		apiReturn.Error(c, "下载到的文件为空")
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		base := path.Base(strings.Split(rawURL, "?")[0])
		name = strings.TrimSuffix(base, path.Ext(base))
	}
	if name == "" || name == "." || name == "/" {
		name = "web-background"
	}

	meta, err := installZipFile(userInfo.ID, tmpPath, name, rawURL)
	if err != nil {
		apiReturn.Error(c, err.Error())
		return
	}
	apiReturn.SuccessData(c, meta)
}

// SetEntry 给网页背景指定/更换入口 html。
//
// 用途：安装时包里有多个 html 让用户选；已安装的包也可以随时换成另一个入口。
func (a *WebBackground) SetEntry(c *gin.Context) {
	userInfo, _ := base.GetCurrentUserInfo(c)
	req := struct {
		ID    string `json:"id"`
		Entry string `json:"entry"`
	}{}
	if err := c.ShouldBindJSON(&req); err != nil {
		apiReturn.ErrorParamFomat(c, err.Error())
		return
	}
	id := sanitizeID(req.ID)
	entry := strings.TrimSpace(strings.ReplaceAll(req.Entry, "\\", "/"))
	if id == "" || entry == "" {
		apiReturn.ErrorParamFomat(c, "id 和 entry 不能为空")
		return
	}

	root := filepath.Clean(webBackgroundRoot(userInfo.ID))
	dir := filepath.Join(root, id)
	if dir != root && !strings.HasPrefix(dir, root+string(os.PathSeparator)) {
		apiReturn.ErrorParamFomat(c, "id 不合法")
		return
	}

	// 入口必须是这个目录里真实存在的 html，防止用 ../ 指到别处
	rel := strings.TrimPrefix(path.Clean("/"+entry), "/")
	if !isHTMLFile(rel) {
		apiReturn.ErrorParamFomat(c, "入口必须是 html 文件")
		return
	}
	target := filepath.Join(dir, filepath.FromSlash(rel))
	if target != dir && !strings.HasPrefix(target, dir+string(os.PathSeparator)) {
		apiReturn.ErrorParamFomat(c, "entry 不合法")
		return
	}
	if ok, _ := cmn.PathExists(target); !ok {
		apiReturn.Error(c, "该 html 文件不存在")
		return
	}

	meta, ok := readWebBackgroundMeta(dir, userInfo.ID)
	if !ok {
		apiReturn.Error(c, "网页背景不存在")
		return
	}
	meta.Entry = rel
	meta.NeedEntry = false
	writeMetaFile(dir, meta)
	// 重新读一次：多 html 的包会把候选列表带回去，前端可继续"更换入口"
	meta, _ = readWebBackgroundMeta(dir, userInfo.ID)
	apiReturn.SuccessData(c, meta)
}

// Delete 删除已安装的网页背景。
func (a *WebBackground) Delete(c *gin.Context) {
	userInfo, _ := base.GetCurrentUserInfo(c)
	req := struct {
		ID string `json:"id"`
	}{}
	if err := c.ShouldBindJSON(&req); err != nil {
		apiReturn.ErrorParamFomat(c, err.Error())
		return
	}
	id := sanitizeID(req.ID)
	if id == "" {
		apiReturn.ErrorParamFomat(c, "id 不合法")
		return
	}
	root := filepath.Clean(webBackgroundRoot(userInfo.ID))
	target := filepath.Join(root, id)
	if target != root && !strings.HasPrefix(target, root+string(os.PathSeparator)) {
		apiReturn.ErrorParamFomat(c, "id 不合法")
		return
	}
	// Windows 上如果浏览器正好在加载这个背景，文件会被静态服务占着，
	// 直接删会报 "being used by another process"。重试几次，让正在进行的请求先结束。
	var lastErr error
	for i := 0; i < 6; i++ {
		lastErr = os.RemoveAll(target)
		if lastErr == nil {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if lastErr != nil {
		apiReturn.Error(c, lastErr.Error())
		return
	}
	apiReturn.Success(c)
}

// builtinWebBackgroundSettingsPath 是内置「星辰人像」壁纸的设置文件。
// 放在面板 data/runtime 下而不是浏览器 IndexedDB：换浏览器、清缓存、换设备后设置都不丢。
func builtinWebBackgroundSettingsPath() string {
	dataDir := strings.TrimSpace(global.DataDir)
	if dataDir == "" {
		dataDir = "."
	}
	return filepath.Join(dataDir, "runtime", "builtin-web-background-settings.json")
}

// GetBuiltinSettings 读取内置网页壁纸的共享设置。
func (a *WebBackground) GetBuiltinSettings(c *gin.Context) {
	values := map[string]interface{}{}
	if b, err := os.ReadFile(builtinWebBackgroundSettingsPath()); err == nil {
		var stored map[string]interface{}
		if json.Unmarshal(b, &stored) == nil && stored != nil {
			values = stored
		}
	}
	apiReturn.SuccessData(c, gin.H{"values": values})
}

// SaveBuiltinSettings 保存内置网页壁纸的共享设置，写入 data/runtime，跨浏览器生效。
func (a *WebBackground) SaveBuiltinSettings(c *gin.Context) {
	req := struct {
		Values map[string]interface{} `json:"values"`
	}{}
	if err := c.ShouldBindJSON(&req); err != nil {
		apiReturn.ErrorParamFomat(c, err.Error())
		return
	}
	if req.Values == nil {
		apiReturn.ErrorParamFomat(c, "values 不能为空")
		return
	}

	clean := make(map[string]interface{}, len(req.Values))
	for key, raw := range req.Values {
		// 设置项都是页面控件 id，限制键名避免写入意外内容
		if key == "" || len(key) > 64 {
			continue
		}
		valid := true
		for _, r := range key {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
				valid = false
				break
			}
		}
		if !valid {
			continue
		}
		switch v := raw.(type) {
		case bool:
			clean[key] = v
		case float64:
			clean[key] = v
		case string:
			if len(v) > 200 {
				v = v[:200]
			}
			clean[key] = v
		default:
			continue
		}
	}
	if len(clean) == 0 {
		apiReturn.ErrorParamFomat(c, "没有可保存的设置")
		return
	}

	payload, err := json.MarshalIndent(clean, "", "  ")
	if err != nil {
		apiReturn.Error(c, err.Error())
		return
	}
	target := builtinWebBackgroundSettingsPath()
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		apiReturn.Error(c, err.Error())
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".builtin-webbg-*.tmp")
	if err != nil {
		apiReturn.Error(c, err.Error())
		return
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(payload); err != nil {
		tmp.Close()
		_ = os.Remove(tmpName)
		apiReturn.Error(c, err.Error())
		return
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		apiReturn.Error(c, err.Error())
		return
	}
	if err := os.Rename(tmpName, target); err != nil {
		_ = os.Remove(tmpName)
		apiReturn.Error(c, err.Error())
		return
	}
	apiReturn.SuccessData(c, gin.H{"values": clean})
}
