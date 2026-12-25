package cli

import (
	"context"
	"flag"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/9star-academy/bakctl/internal/backup"
	"github.com/9star-academy/bakctl/internal/config"
	"github.com/9star-academy/bakctl/internal/storage"
)

func jobAndTarget(cfg *config.Config, name string) (*config.BackupJob, *config.StorageTarget, error) {
	job, ok := cfg.GetJob(name)
	if !ok {
		return nil, nil, fmt.Errorf("未找到任务: %s", name)
	}
	targetName, _, _ := strings.Cut(job.Target, ":")
	target, ok := cfg.GetTarget(targetName)
	if !ok {
		return nil, nil, fmt.Errorf("未找到关联的存储目标: %s", targetName)
	}
	return job, target, nil
}

func (a *App) runBackups(ctx context.Context, args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(a.Err, "用法: bakctl backups <任务名>")
		return 1
	}
	if args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(a.Out, "用法: bakctl backups <任务名>")
		return 0
	}
	job, target, err := jobAndTarget(a.Config, args[0])
	if err != nil {
		fmt.Fprintln(a.Err, err)
		return 1
	}
	client, err := storage.NewClient(target)
	if err != nil {
		fmt.Fprintf(a.Err, "连接存储失败: %v\n", err)
		return 1
	}
	files, err := backup.ListJobBackups(ctx, client, job)
	if err != nil {
		fmt.Fprintf(a.Err, "列举备份失败: %v\n", err)
		return 1
	}
	if len(files) == 0 {
		fmt.Fprintln(a.Out, "该任务暂无备份")
		return 0
	}
	fmt.Fprintln(a.Out, "存储修改时间 (UTC)\t大小 (字节)\t对象键")
	for i := len(files) - 1; i >= 0; i-- {
		file := files[i]
		fmt.Fprintf(a.Out, "%s\t%d\t%s\n", file.LastModified.UTC().Format(time.RFC3339), file.Size, file.Path)
	}
	return 0
}

func (a *App) runRestore(ctx context.Context, args []string) int {
	const usage = "用法: bakctl restore <任务名> --to <本地恢复路径> [--backup <对象键>] [--key <密码>] [--legacy-type <类型>]"
	if len(args) == 0 {
		fmt.Fprintln(a.Err, usage)
		return 1
	}
	if args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(a.Out, usage)
		return 0
	}

	jobName := args[0]
	release, err := a.Config.LockJob(jobName)
	if err != nil {
		fmt.Fprintln(a.Err, err)
		return 1
	}
	defer release()
	latestConfig, err := config.Load(a.Config.Path())
	if err != nil {
		fmt.Fprintln(a.Err, err)
		return 1
	}
	a.Config = latestConfig
	job, target, err := jobAndTarget(latestConfig, jobName)
	if err != nil {
		fmt.Fprintln(a.Err, err)
		return 1
	}

	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	fs.SetOutput(a.Err)
	dest := fs.String("to", "", "本地恢复路径，必须尚不存在")
	fs.StringVar(dest, "dest", "", "--to 的兼容别名")
	legacyType := fs.String("legacy-type", "", "旧版备份类型：file、directory 或 raw")
	key := job.EncryptKey
	fs.Func("key", "解密密码，默认使用任务配置中的密码", func(value string) error {
		key = value
		return nil
	})
	var selected string
	fs.Func("backup", "完整对象键，使用 backups <任务名> 查看", func(value string) error {
		if value == "" {
			return fmt.Errorf("对象键不能为空")
		}
		selected = value
		return nil
	})
	if err := fs.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 1
	}
	if *dest == "" || fs.NArg() != 0 {
		fmt.Fprintln(a.Err, usage)
		return 1
	}

	client, err := storage.NewClient(target)
	if err != nil {
		fmt.Fprintf(a.Err, "连接存储失败: %v\n", err)
		return 1
	}
	files, err := backup.ListJobBackups(ctx, client, job)
	if err != nil {
		fmt.Fprintf(a.Err, "列举备份失败: %v\n", err)
		return 1
	}
	if selected == "" {
		if len(files) == 0 {
			fmt.Fprintln(a.Err, "未找到该任务的任何备份文件")
			return 1
		}
		selected = files[len(files)-1].Path
	} else {
		found := false
		for _, file := range files {
			if file.Path == selected {
				found = true
				break
			}
		}
		if !found {
			fmt.Fprintf(a.Err, "该任务没有对象 %q；请使用 bakctl backups %s 查看完整对象键\n", selected, jobName)
			return 1
		}
	}

	absDest, err := filepath.Abs(*dest)
	if err != nil {
		fmt.Fprintln(a.Err, err)
		return 1
	}
	fmt.Fprintf(a.Out, "==> 正在恢复备份: %s ...\n", selected)
	if *legacyType != "" {
		err = a.Engine.RestoreWithType(ctx, client, selected, key, absDest, *legacyType)
	} else {
		err = a.Engine.RestoreForSource(ctx, client, selected, key, absDest, job.Source)
	}
	if err != nil {
		fmt.Fprintf(a.Err, "❌ 恢复失败: %v\n", err)
		return 1
	}
	if strings.HasSuffix(selected, ".enc") {
		fmt.Fprintf(a.Out, "✔ 数据已成功解密恢复至: %s\n", absDest)
	} else {
		fmt.Fprintf(a.Out, "✔ 数据已成功恢复至: %s\n", absDest)
	}
	return 0
}
