package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/9star-academy/bakctl/internal/backup"
	"github.com/9star-academy/bakctl/internal/config"
	"github.com/9star-academy/bakctl/internal/scheduler"
)

// Prompt again at the field that needs correction, preserving earlier answers.
func (m *terminalMenu) field(label, def string, validate func(string) error) (string, error) {
	for {
		v, err := m.read(label, def, false)
		if err != nil {
			return "", err
		}
		if err := validate(v); err != nil {
			fmt.Fprintln(m.Out, err)
			continue
		}
		return v, nil
	}
}
func required(v string) error {
	if v == "" {
		return errors.New("请填写后继续。")
	}
	return nil
}

func (m *terminalMenu) source() (string, error) {
	kind, err := m.choose("备份什么？", []string{"文件或目录", "SQLite 数据库", "PostgreSQL 数据库"})
	if err != nil {
		return "", err
	}
	label := []string{"源文件或目录路径", "SQLite 数据库文件路径", "PostgreSQL 连接地址（postgres://用户@主机/库名，密码可用 .pgpass）"}[kind]
	tool := []string{"", "sqlite3", "pg_dump"}[kind]
	if tool != "" {
		if _, err := exec.LookPath(tool); err != nil {
			return "", fmt.Errorf("请先安装数据库工具 %s", tool)
		}
	}
	path, err := m.field(label, "", func(s string) error {
		if err := required(s); err != nil {
			return err
		}
		if kind == 2 {
			if !(strings.HasPrefix(s, "postgres://") || strings.HasPrefix(s, "postgresql://") || strings.HasPrefix(s, "pg://")) {
				return errors.New("请输入 PostgreSQL 连接地址")
			}
			_, err := normalizeSource(s)
			return err
		}
		f, err := os.Stat(s)
		if err != nil {
			return err
		}
		if !f.Mode().IsRegular() && !(kind == 0 && f.IsDir()) {
			return errors.New("请选择有效的备份源路径")
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if kind == 1 {
		path = "sqlite://" + path
	}
	return normalizeSource(path)
}
func (m *terminalMenu) target(job string) (string, *config.StorageTarget, error) {
	names := make([]string, 0, len(m.Config.Targets))
	for name := range m.Config.Targets {
		names = append(names, name)
	}
	sort.Strings(names)
	options := append(append([]string{}, names...), "新建本地磁盘目标", "新建 S3 / R2 目标")
	i, err := m.choose("存到哪里？", options)
	if err != nil {
		return "", nil, err
	}
	if i < len(names) {
		return names[i], nil, nil
	}
	def := "disk"
	if i > len(names) {
		def = "cloud"
	}
	if _, ok := m.Config.Targets[def]; ok {
		def = job
	}
	name, err := m.field("为存储位置取名", def, func(s string) error {
		if _, ok := m.Config.Targets[s]; ok {
			return errors.New("这个名称已被使用")
		}
		return config.ValidateName(s)
	})
	if err != nil {
		return "", nil, err
	}
	t := &config.StorageTarget{Name: name}
	if i == len(names) {
		t.Type = "local"
		t.Path, err = m.field("备份存放目录（请选源目录以外的位置）", "", required)
		if err != nil {
			return "", nil, err
		}
	} else {
		t.Type = "s3"
		if t.Bucket, err = m.field("Bucket 名称", "", required); err != nil {
			return "", nil, err
		}
		if t.Endpoint, err = m.read("Endpoint（AWS 默认地址可回车）", "", false); err != nil {
			return "", nil, err
		}
		if t.Region, err = m.read("Region（回车使用默认值）", "", false); err != nil {
			return "", nil, err
		}
		if t.AccessKey, err = m.field("Access Key ID", "", required); err != nil {
			return "", nil, err
		}
		if t.SecretKey, err = m.read("Secret Access Key", "", true); err != nil {
			return "", nil, err
		}
	}
	if err = validateTarget(t); err != nil {
		return "", nil, err
	}
	return name, t, nil
}
func schedulingAvailable() bool {
	if runtime.GOOS != "linux" || os.Geteuid() != 0 {
		return false
	}
	_, err := exec.LookPath("systemctl")
	info, statErr := os.Stat("/run/systemd/system")
	return err == nil && statErr == nil && info.IsDir()
}

func (m *terminalMenu) create() error {
	source, err := m.source()
	if err != nil {
		return err
	}
	name, err := m.field("任务名称（英文、数字或短横线）", "backup", func(s string) error {
		if _, ok := m.Config.GetJob(s); ok {
			return errors.New("已有同名任务，请换一个名称")
		}
		return config.ValidateName(s)
	})
	if err != nil {
		return err
	}
	target, newTarget, err := m.target(name)
	if err != nil {
		return err
	}
	sched := ""
	if schedulingAvailable() {
		sched, err = m.field("备份周期（day@HH:MM、6h 或 manual 手动）", "day@03:00", func(s string) error {
			if s == "manual" {
				return nil
			}
			return scheduler.ValidateSchedule(s)
		})
		if err != nil {
			return err
		}
		if sched == "manual" {
			sched = ""
		}
	} else {
		fmt.Fprintln(m.Out, "当前使用手动备份。在使用 systemd 的 Linux 上，可用 sudo bakctl 管理系统级任务。")
	}
	count, err := m.field("保留最近几份（0 表示全部保留）", "7", func(v string) error {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return errors.New("请输入非负整数")
		}
		return nil
	})
	if err != nil {
		return err
	}
	keep, _ := strconv.Atoi(count)
	password, err := m.read("备份加密密码（回车跳过）", "", true)
	if err != nil {
		return err
	}
	if password != "" {
		again, err := m.read("再次输入密码", "", true)
		if err != nil {
			return err
		}
		if password != again {
			return errors.New("密码不一致，任务未保存")
		}
	}
	job := &config.BackupJob{Name: name, Source: source, Target: target + ":" + name, Schedule: sched, Keep: keep, EncryptKey: password}
	fmt.Fprintf(m.Out, "\n%s · %s → %s · 保留 %d 份（0 为全部）\n", name, displaySource(source), job.Target, keep)
	ok, err := m.confirm("保存任务")
	if err != nil || !ok {
		return err
	}
	if err = m.saveNewJob(job, newTarget); err != nil {
		return err
	}
	ok, err = m.confirm("立即备份并验证")
	if err != nil || !ok {
		return err
	}
	m.backupNow(m.ctx, []string{name}, true)
	return nil
}
func (m *terminalMenu) saveNewJob(j *config.BackupJob, t *config.StorageTarget) error {
	release, err := m.Config.LockJob(j.Name)
	if err != nil {
		return err
	}
	defer release()
	err = m.Config.Update(func(c *config.Config) error {
		if t != nil {
			if err := c.AddTarget(t); err != nil {
				return err
			}
		}
		name, _, _ := strings.Cut(j.Target, ":")
		target, ok := c.GetTarget(name)
		if !ok {
			return errors.New("存储位置已变更，请重新选择")
		}
		if err := backup.CheckDirectoryLocations(j, target); err != nil {
			return err
		}
		return c.AddJob(j)
	})
	if err != nil {
		return err
	}
	fmt.Fprintln(m.Out, "已保存任务", j.Name)
	if j.Schedule != "" {
		if err = m.Scheduler.InstallTimer(m.ctx, j.Name, j.Schedule); err != nil {
			fmt.Fprintf(m.Err, "定时启用失败，可从首页重新启用：%v\n", err)
		}
	}
	return nil
}
