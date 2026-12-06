package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/richtext"
)

type textEditorState struct {
	path         string
	doc          *richtext.Document
	savedVersion uint64
	savedContent string
	diff         *editor.DiffState
	showDiff     int
	diffLayout   int
	inline       string
	wrap         bool
}

var textEditorFilters = []mygo.FileFilter{
	{Name: "文本文件", Extensions: []string{"txt", "md", "markdown", "log"}},
	{Name: "所有文件", Extensions: []string{"*"}},
}

func (w *Workspace) textEditorPage(c *ui.Context) {
	s := &w.textEditor
	ui.Row(c).FillWidth().Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
		if ui.PrimaryButton(c, "新建").Clicked() {
			w.newTextDocument()
		}
		if ui.Button(c, "打开").Clicked() {
			w.openTextDocument()
		}
		if ui.Button(c, "保存").Disabled(s.doc == nil).Clicked() {
			w.saveTextDocument()
		}
		if ui.Button(c, "删除文件").Disabled(s.path == "").Clicked() {
			w.deleteTextDocument()
		}
		ui.Box(c).Grow(1)
		ui.Text(c, textEditorStatus(s)).FontSize(12)
	})

	if s.doc == nil {
		w.panel(c, "文本编辑器", "新建文本，或打开本地文本文件。", func() {
			ui.Text(c, "支持编辑纯文本和 Markdown 文件，并可查看相对上次保存内容的差异。").FontSize(13)
		})
		return
	}

	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Segmented(c, &s.showDiff, "编辑", "差异")
		if s.showDiff == 1 {
			ui.Segmented(c, &s.diffLayout, "并排", "统一")
			ui.Select(c, &s.inline, []string{"单词", "字符", "不高亮"}).Width(130)
		}
		ui.Box(c).Grow(1)
		ui.Text(c, "自动换行").FontSize(12)
		ui.Switch(c, &s.wrap)
	})

	if s.showDiff == 1 {
		s.syncDiff()
		w.panel(c, "文件差异", "对比当前编辑内容与上次保存的版本。", func() {
			if s.currentContent() == s.savedContent {
				ui.Text(c, "当前文件没有差异。").FontSize(13)
				return
			}
			editor.DiffView(c, s.diff).FillWidth().Height(560)
		})
		return
	}

	w.textEditorToolbar(c)
	if richtext.Editor(c, s.doc, richtext.EditorOptions{Label: "文本文件"}).
		FillWidth().Height(560).Changed() {
		s.syncDiff()
	}
}

func (w *Workspace) textEditorToolbar(c *ui.Context) {
	s := &w.textEditor
	doc := s.doc
	format := doc.Formatting()
	button := func(label string, active bool, action func()) {
		b := ui.Button(c, label).KeepFocus().Padding(4, 8)
		if active {
			b.Background(c.Theme().Accent.Alpha(0.18))
		}
		if b.Clicked() {
			action()
		}
	}
	ui.Row(c).FillWidth().Gap(5).Wrap().AlignItems(ui.Center).Children(func() {
		style := "正文"
		if !format.ParagraphsMixed {
			switch format.Paragraph.Heading {
			case 1:
				style = "标题"
			case 2:
				style = "二级标题"
			case 3:
				style = "三级标题"
			}
		}
		if ui.Select(c, &style, []string{"正文", "标题", "二级标题", "三级标题"}).Width(120).Changed() {
			doc.SetHeading(map[string]int{"正文": 0, "标题": 1, "二级标题": 2, "三级标题": 3}[style])
		}
		button("B", format.Bold == richtext.FormatOn, doc.ToggleBold)
		button("I", format.Italic == richtext.FormatOn, doc.ToggleItalic)
		button("U", format.Underline == richtext.FormatOn, doc.ToggleUnderline)
		button("S", format.Strikethrough == richtext.FormatOn, doc.ToggleStrikethrough)
		button("</>", format.Code == richtext.FormatOn, doc.ToggleCode)
		button("• 列表", format.Paragraph.List == richtext.Bullets, func() { doc.ToggleList(richtext.Bullets) })
		button("1. 列表", format.Paragraph.List == richtext.Numbers, func() { doc.ToggleList(richtext.Numbers) })
		button("任务", format.Paragraph.List == richtext.Tasks, func() { doc.ToggleList(richtext.Tasks) })
		button("引用", format.Paragraph.Quote, doc.ToggleQuote)
		button("代码块", format.Paragraph.CodeBlock, doc.ToggleCodeBlock)
		ui.Box(c).Width(1).Height(20).Background(c.Theme().Border)
		button("撤销", doc.CanUndo(), doc.Undo)
		button("重做", doc.CanRedo(), doc.Redo)
	})
}

func (w *Workspace) newTextDocument() {
	if !w.confirmDiscardTextChanges("新建文档") {
		return
	}
	w.setTextDocument("", "")
}

func (w *Workspace) openTextDocument() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: w.mainWindow, Title: "打开文本文件", Filters: textEditorFilters,
	})
	if err != nil {
		w.message = "打开文件选择器失败：" + err.Error()
		return
	}
	if len(paths) == 0 {
		return
	}
	w.openTextPath(paths[0])
}

func (w *Workspace) openTextPath(path string) {
	content, err := os.ReadFile(path)
	if err != nil {
		w.message = "读取文件失败：" + err.Error()
		return
	}
	if !w.confirmDiscardTextChanges("打开其他文件") {
		return
	}
	w.setTextDocument(path, string(content))
}

func (w *Workspace) saveTextDocument() {
	s := &w.textEditor
	if s.doc == nil {
		w.message = "没有可保存的文本。"
		return
	}
	path := s.path
	if path == "" {
		var err error
		path, err = mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent: w.mainWindow, Title: "保存文本文件", DefaultPath: "未命名.md",
			Filters: textEditorFilters, CreateDirectories: true,
		})
		if err != nil {
			w.message = "打开保存文件选择器失败：" + err.Error()
			return
		}
		if path == "" {
			return
		}
	}
	content := serializeTextDocument(s.doc.Text(), path)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		w.message = "保存文件失败：" + err.Error()
		return
	}
	s.path = path
	s.savedVersion = s.doc.Version()
	s.savedContent = content
	s.syncDiff()
	w.message = "文件已保存。"
}

func (w *Workspace) deleteTextDocument() {
	s := &w.textEditor
	if s.path == "" {
		return
	}
	result, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: w.mainWindow, Type: mygo.MessageWarning, Title: "删除文件",
		Message: "确定删除当前文件？", Detail: "此操作不可撤销，未保存的修改也会丢失。",
		Buttons: []string{"取消", "删除"}, DefaultButton: 0, CancelButton: 0,
		DestructiveButtons: []int{1},
	})
	if err != nil {
		w.message = "确认删除文件失败：" + err.Error()
		return
	}
	if result.Button != 1 {
		return
	}
	if err := os.Remove(s.path); err != nil {
		w.message = "删除文件失败：" + err.Error()
		return
	}
	w.setTextDocument("", "")
	w.message = "文件已删除。"
}

func (w *Workspace) confirmDiscardTextChanges(action string) bool {
	if !w.textEditor.isDirty() {
		return true
	}
	result, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: w.mainWindow, Type: mygo.MessageWarning, Title: "未保存的修改",
		Message: action + "会丢弃当前未保存的修改。", Detail: "是否继续？",
		Buttons: []string{"取消", "放弃修改"}, DefaultButton: 0, CancelButton: 0,
		DestructiveButtons: []int{1},
	})
	if err != nil {
		w.message = "确认放弃修改失败：" + err.Error()
		return false
	}
	return result.Button == 1
}

func (w *Workspace) setTextDocument(path, content string) {
	doc := richtext.NewDocument(parseTextDocument(path, content))
	w.textEditor = textEditorState{
		path:         path,
		doc:          doc,
		savedVersion: doc.Version(),
		savedContent: content,
		diffLayout:   int(editor.DiffSplit),
		inline:       "单词",
	}
	w.textEditor.syncDiff()
}

func (s *textEditorState) isDirty() bool {
	return s.doc != nil && s.doc.Version() != s.savedVersion
}

func (s *textEditorState) currentContent() string {
	if s.doc == nil {
		return ""
	}
	if !s.isDirty() {
		return s.savedContent
	}
	return serializeTextDocument(s.doc.Text(), s.path)
}

func (s *textEditorState) syncDiff() {
	if s.doc == nil {
		s.diff = nil
		return
	}
	current := s.currentContent()
	if s.diff == nil {
		s.diff = &editor.DiffState{
			Old: editor.NewBuffer(s.savedContent), New: editor.NewBuffer(current),
		}
	}
	if s.diff.Old.String() != s.savedContent {
		s.diff.Old.Reset(s.savedContent)
	}
	if s.diff.New.String() != current {
		s.diff.New.Reset(current)
	}
	s.diff.Layout = editor.DiffLayout(s.diffLayout)
	s.diff.Inline = editor.DiffInlineWordAlt
	switch s.inline {
	case "字符":
		s.diff.Inline = editor.DiffInlineChar
	case "不高亮":
		s.diff.Inline = editor.DiffInlineNone
	}
	s.diff.Wrap = s.wrap
}

func parseTextDocument(path, content string) richtext.Text {
	if isMarkdownTextFile(path) {
		return richtext.ParseMarkdown(content)
	}
	content = strings.ToValidUTF8(content, "\uFFFD")
	return richtext.TextOf(richtext.Paragraph{Runs: []richtext.Run{{Text: content}}})
}

func serializeTextDocument(content richtext.Text, path string) string {
	if isMarkdownTextFile(path) {
		return content.Markdown()
	}
	return content.PlainText()
}

func isMarkdownTextFile(path string) bool {
	if path == "" {
		return true
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown":
		return true
	default:
		return false
	}
}

func textEditorStatus(s *textEditorState) string {
	if s.path == "" {
		return "未命名.md（未保存）"
	}
	name := filepath.Base(s.path)
	if s.isDirty() {
		return fmt.Sprintf("%s（未保存）", name)
	}
	return name
}
