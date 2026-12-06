package ui

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/MateusBueno2034/LogAnalyzer/internal/analyzer"
	"github.com/MateusBueno2034/LogAnalyzer/internal/export"
	"github.com/MateusBueno2034/LogAnalyzer/internal/parser"
	"github.com/MateusBueno2034/LogAnalyzer/internal/pipeline"
	"github.com/MateusBueno2034/LogAnalyzer/internal/search"
)

const pageSize = 30

type item struct {
	index int64
	label string
	level string
}
type session struct {
	win                 fyne.Window
	paths               []string
	workers             int
	result              *pipeline.Result
	stop                context.CancelFunc
	closing             bool
	busyButtons         []*widget.Button
	status, files, page *widget.Label
	progress            *widget.ProgressBar
	cancel              *widget.Button
	dashboard, patterns *fyne.Container
	level, source       *widget.Select
	query, from, until  *widget.Entry
	regex, reverse      *widget.Check
	rows                *widget.List
	items               []item
	filter              search.Filter
	positions           []int64
	next                int64
	previous, forward   *widget.Button
}

func New(a fyne.App, paths []string) fyne.Window {
	s := &session{win: a.NewWindow("LogAnalyzer 0.1.0"), paths: append([]string(nil), paths...), workers: min(4, runtime.GOMAXPROCS(0))}
	s.win.Resize(fyne.NewSize(1100, 780))
	s.win.SetOnClosed(func() {
		if s.result != nil {
			_ = s.result.Store.Close()
		}
	})
	s.win.SetCloseIntercept(func() {
		s.closing = true
		if s.stop != nil {
			s.stop()
			return
		}
		s.close()
	})
	themeSelect := widget.NewSelect([]string{"Escuro", "Claro"}, func(value string) {
		if value == "Claro" {
			a.Settings().SetTheme(theme.LightTheme())
		} else {
			a.Settings().SetTheme(theme.DarkTheme())
		}
		a.Preferences().SetString("theme", value)
	})
	themeSelect.SetSelected(a.Preferences().StringWithFallback("theme", "Escuro"))
	workers := widget.NewSelect([]string{"1", "2", "3", "4", "5", "6", "7", "8"}, func(v string) { s.workers, _ = strconv.Atoi(v) })
	workers.SetSelected(strconv.Itoa(s.workers))
	s.files = widget.NewLabel("")
	s.refreshFiles()
	format := widget.NewSelect([]string{string(parser.Auto), string(parser.JSON), string(parser.Text), string(parser.HTTP)}, nil)
	format.SetSelected(string(parser.Auto))
	add := s.button("Adicionar arquivo", s.addFile)
	clear := s.button("Limpar seleção", func() { s.paths = nil; s.refreshFiles() })
	run := s.button("Analisar", func() { s.run(parser.Format(format.Selected)) })
	run.Importance = widget.HighImportance
	s.status = widget.NewLabel("Adicione arquivos para começar.")
	s.progress = widget.NewProgressBar()
	s.cancel = widget.NewButton("Cancelar", func() {
		if s.stop != nil {
			s.stop()
			s.cancel.Disable()
		}
	})
	s.cancel.Disable()
	s.dashboard = container.NewVBox(widget.NewLabel("Aguardando análise."))
	s.patterns = container.NewVBox(widget.NewLabel("Aguardando análise."))
	tabs := container.NewAppTabs(
		container.NewTabItemWithIcon("Dashboard", theme.HomeIcon(), container.NewVScroll(s.dashboard)),
		container.NewTabItemWithIcon("Explorador", theme.SearchIcon(), s.explorer()),
		container.NewTabItemWithIcon("Padrões", theme.ListIcon(), container.NewVScroll(s.patterns)),
		container.NewTabItemWithIcon("Relatórios", theme.DownloadIcon(), s.reports()),
		container.NewTabItemWithIcon("Configurações", theme.SettingsIcon(), widget.NewForm(widget.NewFormItem("Tema", themeSelect), widget.NewFormItem("Workers", workers))),
	)
	top := container.NewVBox(container.NewHBox(add, clear, format, run), s.files, widget.NewSeparator())
	bottom := container.NewVBox(widget.NewSeparator(), s.status, container.NewBorder(nil, nil, nil, s.cancel, s.progress))
	s.win.SetContent(container.NewPadded(container.NewBorder(top, bottom, nil, nil, tabs)))
	if len(paths) > 0 {
		fyne.Do(func() { s.run(parser.Auto) })
	}
	return s.win
}

func (s *session) close() {
	s.win.SetCloseIntercept(nil)
	s.win.Close()
}

func (s *session) button(label string, action func()) *widget.Button {
	b := widget.NewButton(label, func() {
		if s.stop == nil && !s.closing {
			action()
		}
	})
	s.busyButtons = append(s.busyButtons, b)
	return b
}

func (s *session) begin(label string) context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	s.stop = cancel
	s.status.SetText(label)
	for _, b := range s.busyButtons {
		b.Disable()
	}
	s.cancel.Enable()
	return ctx
}

func (s *session) finish(label string, err error) bool {
	s.stop()
	s.stop = nil
	if s.closing {
		s.close()
		return false
	}
	for _, b := range s.busyButtons {
		b.Enable()
	}
	s.updateNavigation()
	s.cancel.Disable()
	if errors.Is(err, context.Canceled) {
		s.status.SetText("Operação cancelada.")
		return false
	}
	if err != nil {
		s.status.SetText("A operação falhou.")
		dialog.ShowError(err, s.win)
		return false
	}
	s.status.SetText(label)
	return true
}

func (s *session) refreshFiles() {
	names := make([]string, 0, min(5, len(s.paths)))
	for _, p := range s.paths[:min(5, len(s.paths))] {
		names = append(names, filepath.Base(p))
	}
	if len(s.paths) > 5 {
		names = append(names, "…")
	}
	s.files.SetText(fmt.Sprintf("%d arquivo(s) na seleção   %s", len(s.paths), strings.Join(names, " · ")))
	s.files.Truncation = fyne.TextTruncateEllipsis
}

func (s *session) addFile() {
	d := dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
		if err != nil {
			dialog.ShowError(err, s.win)
			return
		}
		if reader == nil {
			return
		}
		path := reader.URI().Path()
		if err = reader.Close(); err != nil {
			dialog.ShowError(err, s.win)
			return
		}
		if !slices.Contains(s.paths, path) {
			s.paths = append(s.paths, path)
			s.refreshFiles()
		}
	}, s.win)
	d.SetFilter(storage.NewExtensionFileFilter([]string{".log", ".txt", ".jsonl", ".ndjson"}))
	d.Resize(fyne.NewSize(760, 520))
	d.Show()
}

func (s *session) run(format parser.Format) {
	if len(s.paths) == 0 {
		dialog.ShowInformation("Importação", "Adicione ao menos um arquivo.", s.win)
		return
	}
	ctx := s.begin("Analisando arquivos…")
	workers, paths := s.workers, slices.Clone(s.paths)
	s.progress.SetValue(0)
	go func() {
		result, err := pipeline.Run(ctx, paths, format, workers, func(p pipeline.Progress) {
			fyne.Do(func() {
				if p.Total > 0 {
					s.progress.SetValue(min(1, float64(p.Bytes)/float64(p.Total)))
				}
				s.status.SetText(fmt.Sprintf("Analisando · %d / %d bytes · %d registros", p.Bytes, p.Total, p.Records))
			})
		})
		fyne.Do(func() {
			if !s.finish("Análise concluída.", err) {
				if result != nil {
					_ = result.Store.Close()
				}
				return
			}
			if s.result != nil {
				if e := s.result.Store.Close(); e != nil {
					dialog.ShowError(e, s.win)
				}
			}
			s.result = result
			s.progress.SetValue(1)
			s.source.Options = append([]string{"Todos os arquivos"}, result.Sources...)
			s.source.SetSelectedIndex(0)
			s.source.Refresh()
			s.render()
			s.positions = []int64{0}
			s.query.SetText("")
			s.from.SetText("")
			s.until.SetText("")
			s.level.SetSelectedIndex(0)
			s.regex.SetChecked(false)
			s.reverse.SetChecked(false)
			s.items = nil
			s.next = -1
			s.rows.Refresh()
			s.filter = search.Filter{}
			s.loadPage(0, s.positions, s.filter)
		})
	}()
}

func heading(text string) *widget.Label {
	return widget.NewLabelWithStyle(text, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
}

func (s *session) explorer() fyne.CanvasObject {
	s.query = widget.NewEntry()
	s.query.SetPlaceHolder("Pesquisar conteúdo do registro")
	s.regex = widget.NewCheck("Expressão regular", nil)
	s.reverse = widget.NewCheck("Últimos registros primeiro", nil)
	s.level = widget.NewSelect(append([]string{"Todas as severidades"}, parser.Levels[:]...), nil)
	s.level.SetSelectedIndex(0)
	s.source = widget.NewSelect([]string{"Todos os arquivos"}, nil)
	s.source.SetSelectedIndex(0)
	s.from, s.until = widget.NewEntry(), widget.NewEntry()
	s.from.SetPlaceHolder("Início AAAA-MM-DD ou RFC3339")
	s.until.SetPlaceHolder("Fim exclusivo AAAA-MM-DD ou RFC3339")
	find := s.button("Buscar", s.apply)
	s.query.OnSubmitted = func(string) {
		if s.stop == nil {
			s.apply()
		}
	}
	s.page = widget.NewLabel("Nenhuma análise ativa.")
	s.previous = s.button("Anterior", func() {
		if n := len(s.positions); n > 1 {
			s.loadPage(s.positions[n-2], slices.Clone(s.positions[:n-1]), s.filter)
		}
	})
	s.forward = s.button("Próxima", func() {
		if s.next >= 0 && s.result != nil {
			s.loadPage(s.next, append(slices.Clone(s.positions), s.next), s.filter)
		}
	})
	s.next = -1
	s.rows = widget.NewList(func() int { return len(s.items) }, func() fyne.CanvasObject {
		l := widget.NewLabel("")
		l.Truncation = fyne.TextTruncateEllipsis
		dot := canvas.NewCircle(color.Transparent)
		marker := container.NewGridWrap(fyne.NewSize(12, 12), dot)
		return container.NewBorder(nil, nil, container.NewCenter(marker), nil, l)
	}, func(i widget.ListItemID, o fyne.CanvasObject) {
		row := o.(*fyne.Container)
		row.Objects[0].(*widget.Label).SetText(s.items[i].label)
		marker := row.Objects[1].(*fyne.Container).Objects[0].(*fyne.Container)
		dot := marker.Objects[0].(*canvas.Circle)
		dot.FillColor = severityColor(s.items[i].level)
		dot.Refresh()
	})
	s.rows.OnSelected = func(i widget.ListItemID) {
		s.rows.Unselect(i)
		if s.stop == nil && i < len(s.items) {
			s.detail(s.items[i].index)
		}
	}
	filters := container.NewVBox(container.NewBorder(nil, nil, nil, find, s.query), container.NewGridWithColumns(2, s.level, s.source), container.NewGridWithColumns(2, s.from, s.until), container.NewHBox(s.regex, s.reverse))
	s.updateNavigation()
	return container.NewBorder(filters, container.NewHBox(s.previous, s.forward, s.page), nil, nil, s.rows)
}

func (s *session) updateNavigation() {
	if len(s.positions) <= 1 {
		s.previous.Disable()
	} else {
		s.previous.Enable()
	}
	if s.next < 0 {
		s.forward.Disable()
	} else {
		s.forward.Enable()
	}
}

func date(text string) (time.Time, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return time.Time{}, nil
	}
	if v, e := time.Parse("2006-01-02", text); e == nil {
		return v, nil
	}
	return time.Parse(time.RFC3339, text)
}

func (s *session) apply() {
	if s.result == nil {
		return
	}
	f := search.Filter{Text: s.query.Text, Regex: s.regex.Checked, Reverse: s.reverse.Checked}
	if s.level.SelectedIndex() > 0 {
		f.Level = s.level.Selected
	}
	if s.source.SelectedIndex() > 0 {
		f.Source = s.source.Selected
	}
	var err error
	f.From, err = date(s.from.Text)
	if err == nil {
		f.Until, err = date(s.until.Text)
	}
	if err == nil && !f.From.IsZero() && !f.Until.IsZero() && !f.From.Before(f.Until) {
		err = errors.New("O início deve anteceder o fim.")
	}
	if err == nil {
		_, err = f.Compile()
	}
	if err != nil {
		dialog.ShowError(err, s.win)
		return
	}
	s.loadPage(0, []int64{0}, f)
}

func preview(text string, limit int) string {
	for i := range text {
		if i >= limit {
			return strings.Join(strings.Fields(text[:i]), " ") + "…"
		}
	}
	return strings.Join(strings.Fields(text), " ")
}

func (s *session) loadPage(start int64, positions []int64, filter search.Filter) {
	ctx := s.begin("Consultando registros…")
	store := s.result.Store
	go func() {
		rows := make([]item, 0, pageSize)
		next := int64(-1)
		err := search.Walk(ctx, store, filter, start, func(offset int64, r parser.Record) (bool, error) {
			if len(rows) == pageSize {
				next = offset
				return false, nil
			}
			index := offset
			if filter.Reverse {
				index = store.Len() - 1 - offset
			}
			rtime := "sem horário"
			if !r.Time.IsZero() {
				rtime = r.Time.Format("02/01 15:04:05")
			}
			marker := ""
			if r.Problem != "" {
				marker = " [!]"
			}
			rows = append(rows, item{index, fmt.Sprintf("%s%s  ·  %s  ·  %s:%d  ·  %s", r.Level, marker, rtime, filepath.Base(r.Source), r.Line, preview(r.Message, 240)), r.Level})
			return true, nil
		})
		fyne.Do(func() {
			if !s.finish("Consulta concluída.", err) {
				return
			}
			s.items, s.positions, s.next = rows, positions, next
			s.filter = filter
			s.updateNavigation()
			s.page.SetText(fmt.Sprintf("Página %d · %d registro(s)", len(positions), len(rows)))
			s.rows.Refresh()
			s.rows.ScrollToTop()
		})
	}()
}

func (s *session) detail(index int64) {
	ctx := s.begin("Abrindo registro…")
	store := s.result.Store
	go func() {
		r, err := store.At(index)
		fyne.Do(func() {
			if s.finish("Registro aberto.", errors.Join(err, ctx.Err())) {
				s.showRecord(r)
			}
		})
	}()
}

func (s *session) showRecord(r parser.Record) {
	const chunk = 8 << 10
	bounds := []int{0}
	for i := chunk; i < len(r.Raw); i += chunk {
		at := i
		for !utf8.RuneStart(r.Raw[at]) {
			at--
		}
		bounds = append(bounds, at)
	}
	bounds = append(bounds, len(r.Raw))
	text := widget.NewLabel("")
	text.Wrapping = fyne.TextWrapBreak
	text.Selectable = true
	timestamp := "Sem timestamp válido"
	if !r.Time.IsZero() {
		timestamp = r.Time.Format(time.RFC3339Nano)
	}
	meta := widget.NewLabel(fmt.Sprintf("%s · linha %d · %s · %s\n%s", filepath.Base(r.Source), r.Line, r.Level, timestamp, r.Problem))
	copyButton := widget.NewButton("Copiar registro", func() { s.win.Clipboard().SetContent(r.Raw); s.status.SetText("Registro copiado.") })
	scroll := container.NewVScroll(text)
	footer := container.NewHBox(copyButton)
	if len(bounds) == 2 {
		text.SetText(r.Raw)
	} else {
		part := 0
		position := widget.NewLabel("")
		var update func()
		previous := widget.NewButton("Trecho anterior", func() { part--; update() })
		next := widget.NewButton("Próximo trecho", func() { part++; update() })
		update = func() {
			text.SetText(r.Raw[bounds[part]:bounds[part+1]])
			scroll.ScrollToTop()
			position.SetText(fmt.Sprintf("Trecho %d de %d", part+1, len(bounds)-1))
			previous.Enable()
			next.Enable()
			if part == 0 {
				previous.Disable()
			}
			if part+2 == len(bounds) {
				next.Disable()
			}
		}
		update()
		footer.Add(previous)
		footer.Add(next)
		footer.Add(position)
	}
	d := dialog.NewCustom("Registro original", "Fechar", container.NewBorder(meta, footer, nil, nil, scroll), s.win)
	d.Resize(fyne.NewSize(820, 540))
	d.Show()
}

func severityColor(level string) color.Color {
	switch level {
	case "FATAL", "ERROR":
		return color.NRGBA{R: 232, G: 96, B: 106, A: 255}
	case "WARN":
		return color.NRGBA{R: 218, G: 157, B: 62, A: 255}
	case "INFO":
		return color.NRGBA{R: 48, G: 163, B: 150, A: 255}
	case "DEBUG", "TRACE":
		return color.NRGBA{R: 99, G: 141, B: 221, A: 255}
	default:
		return color.NRGBA{R: 136, G: 141, B: 154, A: 255}
	}
}

func (s *session) render() {
	st := s.result.Stats
	overview := fmt.Sprintf("%d arquivos   ·   %.2f MiB   ·   %d registros\n%d erros   ·   %d advertências   ·   %d problemas de parsing\n%s   ·   %.0f registros/s   ·   %d sem timestamp válido", st.Files, float64(st.Bytes)/(1<<20), st.Records, st.Levels["ERROR"]+st.Levels["FATAL"], st.Levels["WARN"], st.Invalid, st.Elapsed.Round(time.Millisecond), st.Rate(), st.WithoutTime)
	dashboard := []fyne.CanvasObject{heading("Visão geral"), widget.NewLabel(overview), widget.NewSeparator(), heading("Distribuição por severidade")}
	for _, level := range parser.Levels {
		bar := widget.NewProgressBar()
		bar.Max = float64(max(st.Records, 1))
		count := st.Levels[level]
		bar.TextFormatter = func() string { return strconv.FormatInt(count, 10) }
		bar.SetValue(float64(count))
		label := container.NewGridWrap(fyne.NewSize(128, 36), widget.NewLabel(level))
		dashboard = append(dashboard, container.NewBorder(nil, nil, label, nil, bar))
	}
	minutes := make([]time.Time, 0, len(st.Minutes))
	var peak int64
	for minute, count := range st.Minutes {
		minutes = append(minutes, minute)
		peak = max(peak, count)
	}
	slices.SortFunc(minutes, time.Time.Compare)
	var series, spikes strings.Builder
	for i, m := range minutes {
		count := st.Minutes[m]
		if i >= len(minutes)-120 {
			fmt.Fprintf(&series, "%s UTC  %s %d\n", m.Format("02/01/2006 15:04"), strings.Repeat("▰", int(24*count/max(peak, 1))), count)
		}
		if count >= 2 && float64(count) >= 2*float64(st.Records-st.WithoutTime-st.UntrackedMinutes)/float64(len(minutes)) {
			fmt.Fprintf(&spikes, "%s UTC · %d · Exemplo %s\n", m.Format("02/01/2006 15:04"), count, preview(st.MinuteExamples[m], 105))
		}
	}
	if len(minutes) > 120 {
		fmt.Fprintf(&series, "Exibindo os 120 minutos mais recentes entre %d agrupados.\n", len(minutes))
	}
	dashboard = append(dashboard, heading("Eventos por minuto"), widget.NewLabel(orEmpty(series.String())), heading("Mensagens recorrentes"), widget.NewLabel(patternText(analyzer.Ranked(st.Messages, 2), 20)))
	s.dashboard.Objects = dashboard
	s.dashboard.Refresh()
	var http, levels strings.Builder
	for code := 100; code <= 599; code++ {
		if n := st.HTTP[code]; n > 0 {
			fmt.Fprintf(&http, "HTTP %d · %d · Exemplo %s\n", code, n, preview(st.HTTPExamples[code], 105))
		}
	}
	for _, level := range parser.Levels {
		if n := st.Levels[level]; n > 0 {
			fmt.Fprintf(&levels, "%s · %d · Exemplo %s\n", level, n, preview(st.LevelExamples[level], 105))
		}
	}
	limits := fmt.Sprintf("Fora do limite de agregação · %d mensagens, %d erros, %d eventos com minuto válido.", st.UntrackedMessages, st.UntrackedErrors, st.UntrackedMinutes)
	s.patterns.Objects = []fyne.CanvasObject{widget.NewLabel("Ocorrências observadas por regras determinísticas. Interprete-as no contexto do sistema."), widget.NewLabel(limits),
		heading("Mensagens repetidas"), widget.NewLabel(patternText(analyzer.Ranked(st.Messages, 2), 100)),
		heading("Erros recorrentes"), widget.NewLabel(patternText(analyzer.Ranked(st.Errors, 2), 100)),
		heading("Timeout e conexão"), widget.NewLabel(patternText(analyzer.Ranked(st.Network, 1), 100)),
		heading("Picos por minuto"), widget.NewLabel(orEmpty(spikes.String())),
		heading("Status HTTP"), widget.NewLabel(orEmpty(http.String())),
		heading("Severidades observadas"), widget.NewLabel(orEmpty(levels.String()))}
	s.patterns.Refresh()
}

func orEmpty(s string) string {
	if s == "" {
		return "Sem ocorrências."
	}
	return strings.TrimSpace(s)
}

func patternText(patterns []analyzer.Pattern, limit int) string {
	var b strings.Builder
	for _, p := range patterns[:min(limit, len(patterns))] {
		fmt.Fprintf(&b, "%d ×   %s   ·   Exemplo %s\n", p.Count, preview(p.Key, 72), preview(p.Example, 105))
	}
	if len(patterns) > limit {
		fmt.Fprintf(&b, "Exibindo %d de %d grupos.\n", limit, len(patterns))
	}
	return orEmpty(b.String())
}

func (s *session) reports() fyne.CanvasObject {
	format := widget.NewSelect([]string{"CSV", "JSON"}, nil)
	format.SetSelected("CSV")
	hide := widget.NewCheck("Ocultar dados potencialmente sensíveis", nil)
	hide.SetChecked(true)
	summary := s.button("Exportar resumo", func() { s.save(format.Selected, hide.Checked, false) })
	records := s.button("Exportar registros filtrados", func() { s.save(format.Selected, hide.Checked, true) })
	warning := widget.NewLabel("A ocultação usa padrões para caminhos de origem, e-mails, IPv4 e algumas credenciais. Revise a exportação antes de compartilhar.")
	warning.Wrapping = fyne.TextWrapWord
	return container.NewVBox(widget.NewForm(widget.NewFormItem("Formato", format)), hide, warning, container.NewHBox(summary, records))
}

func (s *session) save(format string, hide, records bool) {
	if s.result == nil {
		dialog.ShowInformation("Relatórios", "Execute uma análise primeiro.", s.win)
		return
	}
	d := dialog.NewFolderOpen(func(folder fyne.ListableURI, err error) {
		if err != nil {
			dialog.ShowError(err, s.win)
			return
		}
		if folder == nil {
			return
		}
		ctx := s.begin("Exportando relatório…")
		result, filter := s.result, s.filter
		dir := folder.Path()
		go func() {
			path, err := writeReport(ctx, dir, format, hide, records, result, filter)
			fyne.Do(func() {
				if s.finish("Relatório salvo.", err) {
					dialog.ShowInformation("Relatório salvo", path, s.win)
				}
			})
		}()
	}, s.win)
	d.Resize(fyne.NewSize(760, 520))
	d.Show()
}

func writeReport(ctx context.Context, dir, format string, hide, records bool, result *pipeline.Result, filter search.Filter) (string, error) {
	file, err := os.CreateTemp(dir, ".loganalyzer-*.tmp")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	prefix := "resumo"
	if records {
		prefix = "registros"
		err = export.Records(ctx, file, result.Store, filter, format, hide)
	} else {
		err = export.Summary(file, result.Stats, format, hide)
	}
	if err = errors.Join(err, file.Close(), ctx.Err()); err != nil {
		return "", err
	}
	path := filepath.Join(dir, prefix+"-"+time.Now().Format("20060102-150405.000000000")+"."+strings.ToLower(format))
	return path, os.Rename(file.Name(), path)
}
