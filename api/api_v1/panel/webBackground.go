package panel

import (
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

	"sun-panel/api/api_v1/common/apiReturn"
	"sun-panel/api/api_v1/common/base"
	"sun-panel/global"
	"sun-panel/lib/cmn"

	"github.com/gin-gonic/gin"
)

// WebBackground 动态网页背景。
//
// 面板本身只负责三件事：把用户给的网页包解开、落到 uploads 下可持久化的目录、
// 让前端用 iframe 指向它。具体背景是 MoYu 锦鲤池塘还是别的 WebGL 页面都无所谓，
// 只要包里有 index.html。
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
}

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
	// 没有 meta.json 也照样列出来（用户可能直接把文件夹拷进目录）
	if meta.Entry == "" {
		meta.Entry = "index.html"
	}
	if ok, _ := cmn.PathExists(filepath.Join(dir, filepath.FromSlash(meta.Entry))); !ok {
		// 常见情况：包里多套了一层目录
		if found := findEntry(dir); found != "" {
			meta.Entry = found
		} else {
			return meta, false
		}
	}
	if meta.ID == "" {
		meta.ID = filepath.Base(dir)
	}
	if meta.Name == "" {
		meta.Name = meta.ID
	}
	meta.URL = fmt.Sprintf("%s/%s/%s", webBackgroundURLPrefix(userId), meta.ID, meta.Entry)
	meta.Size = dirSize(dir)
	return meta, true
}

// findEntry 在 dir 里找 index.html，最多向下看两层（很多 zip 会带一层顶层目录）。
func findEntry(dir string) string {
	if ok, _ := cmn.PathExists(filepath.Join(dir, "index.html")); ok {
		return "index.html"
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		child := filepath.Join(dir, e.Name())
		if ok, _ := cmn.PathExists(filepath.Join(child, "index.html")); ok {
			return e.Name() + "/index.html"
		}
		subs, err := os.ReadDir(child)
		if err != nil {
			continue
		}
		for _, s := range subs {
			if !s.IsDir() {
				continue
			}
			if ok, _ := cmn.PathExists(filepath.Join(child, s.Name(), "index.html")); ok {
				return e.Name() + "/" + s.Name() + "/index.html"
			}
		}
	}
	return ""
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

	id := sanitizeID(name)
	if id == "" {
		id = "web"
	}
	if len(id) > 40 {
		id = id[:40]
	}
	id = fmt.Sprintf("%s-%s", id, cmn.Md5(fmt.Sprintf("%s%d", name, time.Now().UnixNano()))[:8])

	dest := filepath.Join(root, id)
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return webBackgroundMeta{}, err
	}
	if err := extractZip(&r.Reader, dest); err != nil {
		_ = os.RemoveAll(dest)
		return webBackgroundMeta{}, err
	}

	entry := findEntry(dest)
	if entry == "" {
		_ = os.RemoveAll(dest)
		return webBackgroundMeta{}, fmt.Errorf("压缩包里没有找到 index.html")
	}
	if err := flattenEntry(dest, entry); err != nil {
		_ = os.RemoveAll(dest)
		return webBackgroundMeta{}, err
	}

	meta := webBackgroundMeta{
		ID:          id,
		Name:        name,
		Entry:       "index.html",
		Source:      source,
		InstalledAt: time.Now().Format("2006-01-02 15:04:05"),
	}
	if b, err := json.MarshalIndent(meta, "", "  "); err == nil {
		_ = os.WriteFile(filepath.Join(dest, "meta.json"), b, 0o644)
	}
	meta.URL = fmt.Sprintf("%s/%s/%s", webBackgroundURLPrefix(userId), meta.ID, meta.Entry)
	meta.Size = dirSize(dest)
	return meta, nil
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

	// 1) 上传 zip
	if f, err := c.FormFile("file"); err == nil && f != nil {
		if f.Size > 256<<20 {
			apiReturn.ErrorByCodeAndMsg(c, 1301, "压缩包超过 256MB")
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
		if err := c.SaveUploadedFile(f, tmpPath); err != nil {
			apiReturn.Error(c, err.Error())
			return
		}
		name := strings.TrimSuffix(f.Filename, path.Ext(f.Filename))
		if name == "" {
			name = "web-background"
		}
		meta, err := installZipFile(userInfo.ID, tmpPath, name, "upload")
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
		apiReturn.ErrorByCodeAndMsg(c, 1300, fmt.Sprintf("下载失败：HTTP %d", resp.StatusCode))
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
		apiReturn.ErrorByCodeAndMsg(c, 1300, "下载到的文件为空")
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
