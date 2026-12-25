package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/9star-academy/bakctl/internal/backup"
	"github.com/9star-academy/bakctl/internal/config"
	"github.com/9star-academy/bakctl/internal/scheduler"
	"github.com/9star-academy/bakctl/internal/storage"
	"github.com/9star-academy/bakctl/internal/ui"
)

var back = errors.New("返回首页")

type terminalMenu struct {
	*App
	ctx    context.Context
	reader *bufio.Reader
	tty    *os.File
	p      ui.Palette
}

func terminalMode(f *os.File, args ...string) (string, error) {
	cmd := exec.Command("stty", args...)
	cmd.Stdin = f
	b, err := cmd.Output()
	return strings.TrimSpace(string(b)), err
}
func isTerminal(w any) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	_, err = terminalMode(f, "-g")
	return err == nil
}
func (m *terminalMenu) read(label, fallback string, secret bool) (string, error) {
	if fallback != "" {
		label += " [" + fallback + "]"
	}

	if secret && m.tty != nil {
		mode, err := terminalMode(m.tty, "-g")
		if err != nil {
			return "", err
		}
		if _, err = terminalMode(m.tty, "-echo"); err != nil {
			return "", err
		}
		defer func() { terminalMode(m.tty, mode); fmt.Fprintln(m.Out) }()
	}
	fmt.Fprint(m.Out, label, " › ")
	type reply struct {
		line string
		err  error
	}
	ch := make(chan reply, 1)
	go func() { s, err := m.reader.ReadString('\n'); ch <- reply{s, err} }()
	select {
	case <-m.ctx.Done():
		return "", m.ctx.Err()
	case r := <-ch:
		if r.err != nil {
			return "", r.err
		}
		s := strings.TrimSuffix(strings.TrimSuffix(r.line, "\n"), "\r")
		if !secret {
			s = strings.TrimSpace(s)
		}
		if s == "/back" {
			return "", back
		}
		if s == "" {
			s = fallback
		}
		return s, nil
	}
}
func (m *terminalMenu) choose(label string, options []string) (int, error) {
	fmt.Fprintln(m.Out, label)
	for i, s := range options {
		fmt.Fprintf(m.Out, "  %d. %s\n", i+1, s)
	}
	for {
		s, err := m.read("输入编号", "1", false)
		if err != nil {
			return 0, err
		}
		n, err := strconv.Atoi(s)
		if err == nil && n >= 1 && n <= len(options) {
			return n - 1, nil
		}
		fmt.Fprintln(m.Out, "请输入列表中的编号。")
	}
}
func (a *App) menu(ctx context.Context, in io.Reader) int {
	p := ui.ForWriter(a.Out)
	m := &terminalMenu{App: a, ctx: ctx, reader: bufio.NewReader(in), p: p}
	if isTerminal(in) {
		m.tty = in.(*os.File)
	}
	host, _ := os.Hostname()
	if host == "" {
		host = "localhost"
	}
	fmt.Fprintf(a.Out, "\n%s  %s  %s  %s  %s\n",
		p.Paint("bakctl", p.Accent),
		p.Paint("·", p.Dim),
		p.Paint(host, p.Dim),
		p.Paint("·", p.Dim),
		p.Paint("AES-256-GCM", p.Seal),
	)
	fmt.Fprintln(a.Out, p.Paint("操作中输入 /back 返回首页，0 退出。", p.Dim))
	first := true
	for ctx.Err() == nil {
		cfg, err := config.Load(a.Config.Path())
		if err != nil {
			fmt.Fprintln(a.Err, err)
			return 1
		}
		a.Config = cfg
		jobs := cfg.ListJobs()
		if first && len(jobs) == 0 {
			fmt.Fprintln(a.Out, "还没有备份任务，开始设置第一份备份。")
			err = m.create()
		} else {
			m.status(jobs)
			err = m.home(jobs)
			if errors.Is(err, errQuit) {
				return 0
			}
		}
		first = false
		if errors.Is(err, io.EOF) {
			return 0
		}
		if ctx.Err() != nil {
			return 130
		}
		if err != nil && !errors.Is(err, back) {
			fmt.Fprintln(a.Err, err)
		}
	}
	return 130
}

var errQuit = errors.New("退出菜单")

func (m *terminalMenu) home(jobs []*config.BackupJob) error {
	p := m.p
	fmt.Fprintln(m.Out, p.Rule(76))
	fmt.Fprintf(m.Out, "  %s 新建备份任务\n", p.Paint("1.", p.Accent))
	fmt.Fprintf(m.Out, "  %s 立即备份并验证\n", p.Paint("2.", p.Accent))
	fmt.Fprintf(m.Out, "  %s 恢复备份\n", p.Paint("3.", p.Accent))
	if schedulingAvailable() {
		fmt.Fprintf(m.Out, "  %s 修改 / 重新启用定时\n", p.Paint("4.", p.Accent))
	}
	fmt.Fprintf(m.Out, "  %s 刷新状态\n", p.Paint("5.", p.Accent))
	fmt.Fprintf(m.Out, "  %s\n", p.Paint("0. 退出", p.Dim))
	fmt.Fprintln(m.Out, p.Rule(76))
	choice, err := m.read(p.Paint("选择操作", p.Accent), "", false)
	if err != nil {
		return err
	}
	switch choice {
	case "0", "q":
		return errQuit
	case "1":
		return m.create()
	case "5":
		return nil
	case "4":
		if !schedulingAvailable() {
			return errors.New("定时管理需要在运行 systemd 的 Linux 主机上用 sudo bakctl 打开")
		}
	case "2", "3":
	default:
		return errors.New("请输入菜单中显示的编号")
	}
	j, err := m.pickJob(jobs)
	if err != nil {
		return err
	}
	switch choice {
	case "2":
		m.backupNow(m.ctx, []string{j.Name}, true)
		return nil
	case "3":
		return m.restore(j)
	default:
		return m.reschedule(j)
	}
}

func (m *terminalMenu) pickJob(jobs []*config.BackupJob) (*config.BackupJob, error) {
	if len(jobs) == 0 {
		return nil, errors.New("还没有备份任务，请先新建任务。")
	}
	names := make([]string, len(jobs))
	for i, j := range jobs {
		names[i] = j.Name
	}
	i, err := m.choose("选择任务", names)
	if err != nil {
		return nil, err
	}
	return jobs[i], nil
}
func (m *terminalMenu) status(jobs []*config.BackupJob) {
	p := m.p
	fmt.Fprintln(m.Out)
	fmt.Fprintln(m.Out, p.Rule(76))
	if len(jobs) == 0 {
		fmt.Fprintln(m.Out, p.Paint("暂无任务", p.Dim))
		return
	}
	for _, j := range jobs {
		success := j.LastSuccessAt
		if success.IsZero() && j.LastStatus == "SUCCESS" {
			success = j.LastRunAt
		}
		last := "暂无记录"
		if !success.IsZero() {
			last = success.Local().Format("2006-01-02 15:04:05 MST")
		}
		state, next := "手动", "—"
		if j.Schedule != "" {
			state = "状态未知"
			if s, ok := m.Scheduler.(interface {
				TimerStatus(context.Context, string, string) (string, string, error)
			}); ok {
				lookup, cancel := context.WithTimeout(m.ctx, 3*time.Second)
				v, n, err := s.TimerStatus(lookup, j.Name, j.Schedule)
				cancel()
				if err != nil {
					state += "（" + err.Error() + "）"
				} else {
					state = v
					if n != "" {
						next = n
					}
				}
			}
			state += " · " + j.Schedule
		}
		cipher := p.Paint("明文", p.Dim)
		if j.EncryptKey != "" {
			cipher = p.Paint("AES", p.Seal)
		}
		lastStyled := p.Paint("最近成功 "+last, p.OK)
		if success.IsZero() {
			lastStyled = p.Paint("最近成功 "+last, p.Dim)
		}
		fmt.Fprintf(m.Out, "  %s  %s  %s  %s  %s\n",
			p.Paint(j.Name, p.Bold),
			cipher,
			lastStyled,
			p.Paint(state, p.Dim),
			p.Paint("下次 "+next, p.Dim),
		)
		if j.LastStatus == "FAILED" {
			fmt.Fprintf(m.Out, "    %s %s · %s\n",
				p.Paint("× 上次失败", p.Err),
				j.LastRunAt.Local().Format("01-02 15:04"),
				j.LastMessage,
			)
		}
	}
}
func (m *terminalMenu) restore(j *config.BackupJob) error {
	_, target, err := jobAndTarget(m.Config, j.Name)
	if err != nil {
		return err
	}
	client, err := storage.NewClient(target)
	if err != nil {
		return err
	}
	files, err := backup.ListJobBackups(m.ctx, client, j)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return errors.New("该任务暂无备份")
	}
	slices.Reverse(files)
	options := make([]string, len(files))
	for i, f := range files {
		options[i] = fmt.Sprintf("%s · %d 字节", f.LastModified.Local().Format("2006-01-02 15:04:05 MST"), f.Size)
	}
	i, err := m.choose("按存储时间选择恢复版本（最新在前）", options)
	if err != nil {
		return err
	}
	dest, err := m.read("恢复到新路径", j.Name+"-restored-"+time.Now().Format("20060102-150405"), false)
	if err != nil {
		return err
	}
	args := []string{j.Name, "--backup", files[i].Path, "--to", dest}
	if strings.HasSuffix(files[i].Path, ".enc") {
		key, err := m.read("解密密码（回车使用任务保存的密码）", "", true)
		if err != nil {
			return err
		}
		if key != "" {
			args = append(args, "--key", key)
		}
	}
	if ok, err := m.confirm("将 " + options[i] + " 恢复至 " + dest); err != nil || !ok {
		return err
	}
	m.runRestore(m.ctx, args)
	return nil
}
func (m *terminalMenu) confirm(question string) (bool, error) {
	for {
		s, err := m.read(question+"？(Y/n)", "y", false)
		if err != nil {
			return false, err
		}
		switch strings.ToLower(s) {
		case "y", "yes":
			return true, nil
		case "n", "no":
			return false, nil
		}
		fmt.Fprintln(m.Out, "请输入 y 或 n。")
	}
}
func (m *terminalMenu) reschedule(j *config.BackupJob) error {
	sched := j.Schedule
	if sched == "" {
		sched = "day@03:00"
	}
	sched, err := m.read("定时周期（day@02:00、6h 等）", sched, false)
	if err != nil {
		return err
	}
	if err = scheduler.ValidateSchedule(sched); err != nil {
		return err
	}
	release, err := m.Config.LockJob(j.Name)
	if err != nil {
		return err
	}
	defer release()
	// Persist the requested schedule first. The dashboard compares it to the
	// installed timer so interrupted or failed changes remain visible and retryable.
	err = m.Config.Update(func(c *config.Config) error {
		cur, ok := c.Jobs[j.Name]
		if !ok || !cur.CreatedAt.Equal(j.CreatedAt) || cur.Schedule != j.Schedule {
			return errors.New("任务已变更，请刷新后重试")
		}
		cur.Schedule = sched
		return nil
	})
	if err != nil {
		return err
	}
	if err = m.Scheduler.InstallTimer(m.ctx, j.Name, sched); err != nil {
		return fmt.Errorf("定时设置已保存，应用失败，可重新启用：%w", err)
	}
	fmt.Fprintln(m.Out, "定时已启用 ·", sched)
	return nil
}
func (a *App) verifyArtifact(ctx context.Context, j *config.BackupJob, target *config.StorageTarget, key string) error {
	dir, err := os.MkdirTemp("", "bakctl-verify-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	client, err := storage.NewClient(target)
	if err != nil {
		return err
	}
	dest := filepath.Join(dir, "restored")
	if err = a.Engine.RestoreForSource(ctx, client, key, j.EncryptKey, dest, j.Source); err != nil {
		return err
	}
	if strings.HasPrefix(j.Source, "sqlite://") {
		out, err := exec.CommandContext(ctx, "sqlite3", "-readonly", dest, "PRAGMA integrity_check;").CombinedOutput()
		if err != nil {
			return fmt.Errorf("SQLite 验证失败: %w (%s)", err, out)
		}
		if strings.TrimSpace(string(out)) != "ok" {
			return fmt.Errorf("SQLite 完整性检查失败: %s", out)
		}
	}
	return nil
}
