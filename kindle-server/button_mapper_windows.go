//go:build windows

package main

import "errors"

func platformFindButtonMapperProc(string) ([]int, string) {
	return nil, ""
}

func platformSignalButtonMapper(int) error {
	return errors.New("不支持向 Windows 进程发送 SIGHUP")
}
