package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"time"

	"market-thermometer/internal/plugin/ext"
)

func cmdPlugin(args []string) error {
	const usage = "用法: mt plugin add-source [-db data/mt.db] [-name 源名称] 本地目录"
	if len(args) == 0 || args[0] != "add-source" {
		return errors.New(usage)
	}
	fs := flag.NewFlagSet("plugin add-source", flag.ContinueOnError)
	name := fs.String("name", "", "插件源名称（可选）")
	a, err := setup(fs, args[1:])
	if err != nil {
		return err
	}
	defer a.store.Close()
	defer ext.CloseAll()
	if fs.NArg() != 1 {
		return errors.New(usage)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	src, err := a.pmgr.AddLocalSource(ctx, *name, fs.Arg(0))
	if err != nil {
		return err
	}
	fmt.Printf("已登记插件源 %s（%s）\n", src.Name, src.ID)
	return nil
}
