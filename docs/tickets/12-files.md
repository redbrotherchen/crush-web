# T12 文件只读查看(SPEC D4 P1,本地磁盘版)

## 目标

会话的文件页:展示会话关联的 tracked files(filetracker),点击查看文件内容(只读)。手机上「确认代码改没改对」的核心能力。

> ⚠️ 重大事实修正(00-index §B):crush server **没有读文件内容 API**;`filetracker/files` 返回 `[]string` 路径。文件内容由 **web 壳直接读本地磁盘**(web 壳与 crush server 同机运行)。安全规则(钉死):**只服务出现在该会话 filetracker 列表里的路径**,列表外路径一律 403——这就是路径穿越防护,不做其他放开。
> ⚠️ 形态修正:文件页是**独立页面**(复用 base 布局),不是会话页内 tab;T08 头部的「文件」链接指向本页。

## 范围

- `internal/web/files.go`,init() 注册两个路由:
  1. `GET /workspaces/{id}/sessions/{sid}/files` — 整页(renderPage):
     - `api.ListFileTrackerFiles` 得 `[]string` 路径列表,渲染 `.file-list`;每项链接 `?path=<url.QueryEscape>` 经 HTMX 加载内容到 `#file-content` 区(hx-get 内容路由,hx-target `#file-content`)
     - 空列表 → 空态(`.empty`「本会话暂无文件记录」);crush 不可达 → 错误卡片 + 重试
  2. `GET /workspaces/{id}/sessions/{sid}/file?path=<url编码>` — 内容片段(renderFragment):
     - **安全校验**:重新调 `api.ListFileTrackerFiles`,规范化(`filepath.Clean`;相对路径先 `filepath.Join(wsPath, p)`,wsPath 来自 `api.ListWorkspaces` 找 id 的 `Path`)后检查请求路径是否在列表中;不在 → 403 片段「不允许访问该文件」
     - `os.ReadFile`;>1MB 截断(只读前 1MB)+ 提示「文件过大,已截断」
     - 二进制判断:前 512 字节 `http.DetectContentType`,非 `text/*`(且非空文件常见 json/xml 等文本 type)→ 片段「二进制文件,不支持预览」
     - 文本 → `<pre class="file-content">` 展示(html/template 自动转义)
- `internal/templates/files.html`:
  - `{{define "content"}}`(整页):头部(「← 返回会话」)+ `.file-list` + `<div id="file-content">点击左侧文件查看内容</div>`;移动端上下布局
  - `{{define "filecontent"}}`(片段):文件名 + `<pre>` 或提示

## 不做

- 文件编辑(SPEC D6)、diff 视图、搜索、图片预览(一律按二进制处理)

## 前置依赖

T03(ListFileTrackerFiles/ListWorkspaces)、T05(renderPage/renderFragment/样式)、T08(头部链接——同波次,仅契约依赖)

## 涉及文件(独占)

- `internal/web/files.go`、`internal/web/files_test.go`
- `internal/templates/files.html`

## 实现要点

- 路径规范化比较:统一 `filepath.Clean`;Windows 大小写不敏感可用 `strings.EqualFold` 比较(简单起见加上)
- url.QueryEscape/PathEscape 由模板自动生成链接;中文/空格路径必须可用
- 读取失败(文件已删除/权限)→ 片段内错误文案,不 500 白页
- 构建命令见 00-index §6

## 验收标准

1. 文件页列出 tracked files;点击显示内容,文本正确转义(内容含 `<script>` 原样显示)
2. 路径含空格/中文的文件可正常打开
3. 列表外路径(如 `../../etc/passwd`、任意绝对路径)→ 403 片段
4. >1MB 文件截断提示;二进制文件显示「不支持预览」
5. 无文件时空态;crush 不可达错误卡片

## 测试要求

- httptest(t.Tempdir 造真实文件 + mock crushapi 经 httptest server 返回路径列表):列表渲染、内容片段、转义断言、403(列表外路径)、截断(造 >1MB 文件)、二进制(含 NUL 字节文件)、中文/空格文件名
- 纯函数:路径规范化与列表成员判断(相对/绝对/大小写)
