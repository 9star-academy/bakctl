package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/9star-academy/bakctl/internal/config"
	"github.com/9star-academy/bakctl/internal/storage"
)

func (a *App) runRecover(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("recover", flag.ContinueOnError)
	fs.SetOutput(a.Err)
	file := fs.String("file", "", "本地备份文件路径")
	bucket := fs.String("bucket", "", "S3 Bucket 名称")
	object := fs.String("object", "", "S3 备份对象的完整键名")
	endpoint := fs.String("endpoint", "", "S3 兼容终端节点")
	region := fs.String("region", "", "S3 Region（AWS 默认 us-east-1，自定义 endpoint 默认 auto）")
	dest := fs.String("to", "", "本地恢复路径，必须尚不存在")
	key := fs.String("key", "", "解密密码")
	legacyType := fs.String("legacy-type", "", "旧版备份类型（file、directory 或 raw）")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "用法:")
		fmt.Fprintln(fs.Output(), "  bakctl recover --file <路径> --to <路径> [选项]")
		fmt.Fprintln(fs.Output(), "  bakctl recover --bucket <Bucket> --object <对象键> --to <路径> [选项]")
		fmt.Fprintln(fs.Output(), "S3 静态凭据从 AWS_ACCESS_KEY_ID 和 AWS_SECRET_ACCESS_KEY 读取。")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 1
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(a.Err, "recover 不接受位置参数")
		return 1
	}
	if *dest == "" {
		fmt.Fprintln(a.Err, "必须指定恢复路径 (--to)")
		return 1
	}

	var local, s3 bool
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "file":
			local = true
		case "bucket", "object", "endpoint", "region":
			s3 = true
		}
	})

	var client storage.Client
	var objectKey string
	switch {
	case local && s3:
		fmt.Fprintln(a.Err, "不能同时使用 --file 和 S3 来源选项")
		return 1
	case local:
		dir, name := filepath.Split(*file)
		if name == "" {
			fmt.Fprintln(a.Err, "--file 必须指定本地备份文件")
			return 1
		}
		if dir == "" {
			dir = "."
		}
		client = storage.NewLocalClient(dir)
		objectKey = name
	case s3:
		if *bucket == "" || *object == "" {
			fmt.Fprintln(a.Err, "S3 恢复必须同时指定 --bucket 和 --object")
			return 1
		}
		accessKey, secretKey := os.Getenv("AWS_ACCESS_KEY_ID"), os.Getenv("AWS_SECRET_ACCESS_KEY")
		if accessKey == "" || secretKey == "" {
			fmt.Fprintln(a.Err, "S3 恢复需要设置 AWS_ACCESS_KEY_ID 和 AWS_SECRET_ACCESS_KEY")
			return 1
		}
		s3Client, err := storage.NewS3Client(&config.StorageTarget{
			Endpoint: *endpoint, Bucket: *bucket, Region: *region,
			AccessKey: accessKey, SecretKey: secretKey,
		})
		if err != nil {
			fmt.Fprintf(a.Err, "配置 S3 存储失败: %v\n", err)
			return 1
		}
		client = s3Client
		objectKey = *object
	default:
		fmt.Fprintln(a.Err, "必须指定备份来源 (--file 或 --bucket 与 --object)")
		return 1
	}

	if err := a.Engine.RestoreWithType(ctx, client, objectKey, *key, *dest, *legacyType); err != nil {
		fmt.Fprintf(a.Err, "❌ 恢复失败: %v\n", err)
		return 1
	}
	fmt.Fprintf(a.Out, "✔ 数据已恢复至 %s\n", *dest)
	return 0
}
